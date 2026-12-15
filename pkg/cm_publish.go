package pkg

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/samber/lo"
	"github.com/wttech/aemc/pkg/cm"
	"github.com/wttech/aemc/pkg/common/cix"
	"github.com/wttech/aemc/pkg/common/fmtx"
	"github.com/wttech/aemc/pkg/common/gitx"
)

// publishRetries is how many times a push is repeated when another job published to the same branch meanwhile.
const publishRetries = 3

// Repositories lists the git repositories of the program.
func (m *CloudManager) Repositories(ctx context.Context) (*cm.Program, []cm.Repository, error) {
	client, program, err := m.FindProgram(ctx, "")
	if err != nil {
		return nil, nil, err
	}
	repositories, err := client.Repositories(ctx, *program)
	return program, repositories, err
}

// FindRepository reads the repository named or identified by ref; with ref empty, the repository the pipeline builds,
// together with the branch it builds ('refs/tags/…' for a tag).
func (m *CloudManager) FindRepository(ctx context.Context, ref string) (*cm.Repository, string, error) {
	client, program, err := m.FindProgram(ctx, "")
	if err != nil {
		return nil, "", err
	}
	branch := ""
	if ref == "" {
		_, _, pipeline, err := m.FindPipeline(ctx, "", "")
		if err != nil {
			return nil, "", fmt.Errorf("%w, or the repository with '--repository'", err)
		}
		phase, ok := pipeline.BuildPhase()
		if !ok {
			return nil, "", fmt.Errorf("pipeline %s builds no code from git; name the repository with '--repository'", fmtx.Quote(pipeline.Name))
		}
		ref, branch = phase.RepositoryID, phase.Branch
	}
	repositories, err := client.Repositories(ctx, *program)
	if err != nil {
		return nil, "", err
	}
	repository, err := findByRef(repositories, ref, "repository", func(r cm.Repository) (string, string) { return r.ID, r.Name })
	return repository, branch, err
}

// PublishTarget resolves where to publish: the repository named or identified by repositoryRef, or the one the pipeline builds;
// the branch given, or the one the pipeline builds.
func (m *CloudManager) PublishTarget(ctx context.Context, repositoryRef, branch string) (*cm.Repository, string, error) {
	repository, built, err := m.FindRepository(ctx, repositoryRef)
	if err != nil {
		return nil, "", err
	}
	if branch == "" {
		if strings.HasPrefix(built, "refs/tags/") {
			return nil, "", fmt.Errorf("the pipeline builds tag '%s'; name the branch to publish to with '--branch'", strings.TrimPrefix(built, "refs/tags/"))
		}
		branch = built
	}
	if branch == "" {
		return nil, "", fmt.Errorf("name the branch with '--branch'")
	}
	if !repository.Hosted() {
		return nil, "", fmt.Errorf("repository %s is in the program's own git service (type '%s', Bring Your Own Git), which Cloud Manager reads directly; push there instead", fmtx.Quote(repository.Name), repository.Type)
	}
	if !strings.HasPrefix(repository.RepositoryURL, "https://") {
		return nil, "", fmt.Errorf("repository %s has no HTTPS address to push to: '%s'", fmtx.Quote(repository.Name), repository.RepositoryURL)
	}
	return repository, branch, nil
}

// Publish pushes a snapshot of dir to a branch of a repository Cloud Manager hosts, with the git credentials under 'cm.git'.
func (m *CloudManager) Publish(ctx context.Context, repository cm.Repository, branch, dir string, singleCommit bool) (*cm.Publication, error) {
	return m.publish(ctx, repository, branch, dir, singleCommit, nil)
}

// PublishForRun publishes dir to the branch the pipeline run builds. Right before pushing, the pipeline is made free as
// opts.IfBusy says, so a busy pipeline gets nothing pushed that it would build later. The pipeline is returned as it is
// after publishing: read again when it was awaited, as its ref may have changed meanwhile.
func (m *CloudManager) PublishForRun(ctx context.Context, client *cm.Client, pipeline cm.Pipeline, dir string, opts cm.RunOptions) (*cm.Publication, *cm.Pipeline, error) {
	repository, branch, err := m.PublishTarget(ctx, "", opts.Ref)
	if err != nil {
		return nil, nil, err
	}
	awaited := false
	publication, err := m.publish(ctx, *repository, branch, dir, false, func(ctx context.Context) error {
		freed, err := m.BeforePublish(ctx, client, pipeline, opts)
		awaited = awaited || freed
		return err
	})
	if err != nil || !awaited {
		return publication, &pipeline, err
	}
	fresh, err := cm.Read[cm.Pipeline](ctx, client, pipeline.Links)
	return publication, fresh, err
}

func (m *CloudManager) publish(ctx context.Context, repository cm.Repository, branch, dir string, singleCommit bool, beforePush func(context.Context) error) (*cm.Publication, error) {
	cv := m.aem.config.Values()
	askpass, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("cannot find the aem binary to answer git's credential prompts: %w", err)
	}
	publication, err := cm.Publish(ctx, gitx.Git{}, repository.RepositoryURL, branch, cm.PublishOptions{
		Dir:          lo.CoalesceOrEmpty(dir, "."),
		SingleCommit: singleCommit,
		Credentials:  gitx.Credentials{Username: cv.GetString("cm.git.username"), Password: cv.GetString("cm.git.password")},
		Askpass:      askpass,
		Terminal:     cix.Terminal(os.Stdin),
		Retries:      publishRetries,
		BeforePush:   beforePush,
	})
	if publication != nil {
		publication.Repository = repository.Name
	}
	return publication, err
}
