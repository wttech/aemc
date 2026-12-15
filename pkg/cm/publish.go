package cm

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/common/gitx"
)

// Publishing pushes a snapshot of a directory to a git branch Cloud Manager builds from, as one commit whose message names
// the source commit. The branch is a deploy target: by default each snapshot is a commit on top of the branch, so pushing
// never overwrites anything and needs no force; with SingleCommit the branch holds the latest snapshot only.
const (
	PublishAppend       = "append"
	PublishSingleCommit = "single-commit"
)

// PublishOptions say what to publish and how git reaches the remote.
type PublishOptions struct {
	// Dir is the directory to publish, as it is on disk (see gitx.Store.WriteSnapshot).
	Dir string
	// SingleCommit replaces the branch with one commit holding the snapshot alone.
	SingleCommit bool
	Credentials  gitx.Credentials
	// Askpass is the program git asks for the credentials: the aem binary.
	Askpass string
	// Terminal tells whether git may prompt for credentials.
	Terminal bool
	// Retries is how many times a push refused because the branch moved meanwhile (another job published) is repeated.
	Retries int
	// BeforePush is asked right before each push, so nothing is pushed when it refuses, e.g. while the pipeline is busy;
	// it is not asked when the branch already holds the snapshot, as nothing is pushed then.
	BeforePush func(ctx context.Context) error
}

// Publication is the outcome of publishing.
type Publication struct {
	Repository    string `json:"repository,omitempty" yaml:"repository,omitempty"`
	RepositoryURL string `json:"repositoryUrl" yaml:"repository_url"`
	Branch        string `json:"branch" yaml:"branch"`
	Mode          string `json:"mode" yaml:"mode"`
	// Commit is what the branch points at now: the published commit, or the one already holding the same snapshot.
	Commit string `json:"commit" yaml:"commit"`
	// Previous is what the branch pointed at before; empty when it did not exist.
	Previous string `json:"previous,omitempty" yaml:"previous,omitempty"`
	// SourceCommit is the last commit of the repository the directory is in; empty outside a repository.
	SourceCommit string `json:"sourceCommit,omitempty" yaml:"source_commit,omitempty"`
	// Dirty tells that the directory differed from the source commit.
	Dirty   bool `json:"dirty" yaml:"dirty"`
	Files   int  `json:"files" yaml:"files"`
	Changed bool `json:"changed" yaml:"changed"`
}

// Publish pushes a snapshot of opts.Dir to a branch of the repository at url. The same snapshot is pushed once: when the
// branch already holds it, nothing is pushed. A push refused because another job published meanwhile is repeated on the new tip.
func Publish(ctx context.Context, git gitx.Git, url, branch string, opts PublishOptions) (*Publication, error) {
	if err := git.CheckBranch(ctx, branch); err != nil {
		return nil, err
	}
	store, err := gitx.NewStore(ctx, git)
	if err != nil {
		return nil, err
	}
	defer func() { _ = store.Close() }()

	snapshot, err := store.WriteSnapshot(ctx, git, opts.Dir)
	if err != nil {
		return nil, err
	}
	logSnapshot(opts.Dir, snapshot)
	message := publishMessage(opts.Dir, snapshot)
	author, committer := publishIdentities(snapshot)
	remote := store.Git.Remote(opts.Credentials, opts.Askpass, opts.Terminal)
	publication := &Publication{
		RepositoryURL: url,
		Branch:        branch,
		Mode:          PublishAppend,
		Dirty:         snapshot.Dirty,
		Files:         snapshot.Files,
	}
	if opts.SingleCommit {
		publication.Mode = PublishSingleCommit
	}
	if snapshot.Source != nil {
		publication.SourceCommit = snapshot.Source.SHA
	}
	for attempt := 0; ; attempt++ {
		tip, err := remote.RemoteTip(ctx, url, branch)
		if err != nil {
			return nil, remoteError(url, err)
		}
		parent := ""
		if tip != "" && !opts.SingleCommit {
			if tip, err = remote.FetchTip(ctx, url, branch); err != nil {
				return nil, remoteError(url, err)
			}
			tree, err := store.TreeOf(ctx, tip)
			if err != nil {
				return nil, err
			}
			if tree == snapshot.Tree {
				publication.Previous, publication.Commit = tip, tip
				return publication, nil
			}
			parent = tip
		}
		commit, err := store.CommitTree(ctx, snapshot.Tree, parent, message, author, committer)
		if err != nil {
			return nil, err
		}
		publication.Previous, publication.Commit = tip, commit
		if commit == tip {
			return publication, nil
		}
		if opts.BeforePush != nil {
			if err := opts.BeforePush(ctx); err != nil {
				return nil, err
			}
		}
		err = remote.Push(ctx, url, commit, branch, opts.SingleCommit, tip)
		if errors.Is(err, gitx.ErrPushRejected) && attempt < opts.Retries {
			log.Infof("branch '%s' > moved while publishing, as another job published; publishing on its new tip", branch)
			continue
		}
		if err != nil {
			return nil, remoteError(url, err)
		}
		publication.Changed = true
		return publication, nil
	}
}

func logSnapshot(dir string, snapshot *gitx.Snapshot) {
	if len(snapshot.Nested) > 0 {
		log.Infof("directory '%s' > nested git checkouts included as plain files: %s", dir, strings.Join(snapshot.Nested, ", "))
	}
	if len(snapshot.Gitlinks) > 0 {
		log.Warnf("directory '%s' > submodules without a checkout published as references, which Cloud Manager may not resolve: %s", dir, strings.Join(snapshot.Gitlinks, ", "))
	}
	if len(snapshot.LFSPointers) > 0 {
		log.Warnf("directory '%s' > files holding Git LFS pointers instead of their content: %s; run 'git lfs pull' before publishing", dir, strings.Join(snapshot.LFSPointers, ", "))
	}
	switch {
	case snapshot.Source == nil:
		log.Infof("directory '%s' > not in a git repository, published as it is", dir)
	case snapshot.Dirty:
		log.Infof("directory '%s' > differs from commit '%s', published as it is", dir, snapshot.Source.SHA)
	}
}

// publishMessage names the source, so a commit Cloud Manager builds leads back to the code it came from.
func publishMessage(dir string, snapshot *gitx.Snapshot) string {
	if snapshot.Source == nil {
		return fmt.Sprintf("Publish %s\n\nSource: directory outside a git repository\n", filepath.Base(dir))
	}
	subject := snapshot.Source.Subject
	if subject == "" {
		subject = "Publish " + snapshot.Source.SHA
	}
	source := snapshot.Source.SHA
	if snapshot.Dirty {
		source += " with changes not committed"
	}
	return fmt.Sprintf("%s\n\nSource: %s\n", subject, source)
}

// publishIdentity is who publishes a directory outside a git repository, or a commit without a complete identity.
var publishIdentity = gitx.Identity{Name: "AEM Compose", Email: "aemc@localhost"}

// publishIdentities take the source commit's author and committer, so publishing the same source again gives the same commit.
func publishIdentities(snapshot *gitx.Snapshot) (gitx.Identity, gitx.Identity) {
	fallback := publishIdentity
	fallback.Date = strconv.FormatInt(time.Now().Unix(), 10) + " +0000"
	if snapshot.Source == nil {
		return fallback, fallback
	}
	complete := func(i gitx.Identity) gitx.Identity {
		if i.Name == "" || i.Email == "" || i.Date == "" {
			return fallback
		}
		return i
	}
	return complete(snapshot.Source.Author), complete(snapshot.Source.Committer)
}

// PublishAuthError tells that the remote refused the credentials or the client.
type PublishAuthError struct {
	URL   string
	Cause error
}

func (e *PublishAuthError) Error() string {
	return fmt.Sprintf("git access to '%s' refused: %s; check 'cm.git.username' and 'cm.git.password' (AEM_CM_GIT_USERNAME, AEM_CM_GIT_PASSWORD): "+
		"the password comes from 'Access Repo Info' in Cloud Manager, expires after a year and is invalidated by generating a new one; "+
		"an HTTP 403 may also mean Cloud Manager refuses this git version", e.URL, e.Cause)
}

func (e *PublishAuthError) Unwrap() error { return e.Cause }

// remoteError tells a refused access apart from other failures of a git command reaching the remote.
func remoteError(url string, err error) error {
	var gitErr *gitx.Error
	if !errors.As(err, &gitErr) {
		return err
	}
	stderr := strings.ToLower(gitErr.Stderr)
	// git erases a stored password the server refused and then reports only that it cannot read one (Adobe behavior cm-git-refused-credential)
	for _, refused := range []string{"authentication failed", "could not read username", "could not read password", "terminal prompts disabled", "403", "401"} {
		if strings.Contains(stderr, refused) {
			return &PublishAuthError{URL: url, Cause: err}
		}
	}
	return err
}
