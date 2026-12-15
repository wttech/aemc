package cm

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg/common/gitx"
)

// Publishing is tested against a local bare repository standing in for Cloud Manager git.

func TestPublishCreatesBranchThenAppendsOnlyChanges(t *testing.T) {
	ctx := context.Background()
	git, remote, source := publishFixture(t)

	first, err := Publish(ctx, git, remote, "release", PublishOptions{Dir: source})
	require.NoError(t, err)
	assert.True(t, first.Changed)
	assert.Empty(t, first.Previous)
	assert.Equal(t, []string{first.Commit}, parents(t, git, remote, first.Commit), "the first snapshot has no parent")
	assert.Equal(t, PublishAppend, first.Mode)
	assert.Contains(t, message(t, git, remote, first.Commit), "Source: "+first.SourceCommit)

	again, err := Publish(ctx, git, remote, "release", PublishOptions{Dir: source})
	require.NoError(t, err)
	assert.False(t, again.Changed, "the branch already holds the snapshot")
	assert.Equal(t, first.Commit, again.Commit)

	writeFile(t, source, "pom.xml", "<project version='2'/>")
	commitAll(t, git.With(source), "Bump version")
	second, err := Publish(ctx, git, remote, "release", PublishOptions{Dir: source})
	require.NoError(t, err)
	assert.True(t, second.Changed)
	assert.Equal(t, first.Commit, second.Previous)
	assert.Equal(t, []string{second.Commit, first.Commit}, parents(t, git, remote, second.Commit), "appended on top of the previous snapshot")
	assert.True(t, strings.HasPrefix(message(t, git, remote, second.Commit), "Bump version\n"))
}

func TestPublishAppendsOnTopOfExistingHistory(t *testing.T) {
	ctx := context.Background()
	git, remote, source := publishFixture(t)
	// the branch holds history pushed by hand before
	other := t.TempDir()
	run(t, git.With(other), "init", "--quiet")
	writeFile(t, other, "README.md", "pushed by hand")
	commitAll(t, git.With(other), "Manual push")
	run(t, git.With(other), "push", "--quiet", remote, "HEAD:refs/heads/main")
	manual := strings.TrimSpace(run(t, git.With(other), "rev-parse", "HEAD"))

	published, err := Publish(ctx, git, remote, "main", PublishOptions{Dir: source})
	require.NoError(t, err)
	assert.True(t, published.Changed)
	assert.Equal(t, manual, published.Previous)
	assert.Equal(t, []string{published.Commit, manual}, parents(t, git, remote, published.Commit), "nothing is overwritten")
}

func TestPublishSingleCommitReplacesBranchDeterministically(t *testing.T) {
	ctx := context.Background()
	git, remote, source := publishFixture(t)
	appended, err := Publish(ctx, git, remote, "release", PublishOptions{Dir: source})
	require.NoError(t, err)
	writeFile(t, source, "pom.xml", "<project version='2'/>")
	commitAll(t, git.With(source), "Bump version")
	_, err = Publish(ctx, git, remote, "release", PublishOptions{Dir: source})
	require.NoError(t, err)

	single, err := Publish(ctx, git, remote, "release", PublishOptions{Dir: source, SingleCommit: true})
	require.NoError(t, err)
	assert.True(t, single.Changed)
	assert.Equal(t, PublishSingleCommit, single.Mode)
	assert.Equal(t, []string{single.Commit}, parents(t, git, remote, single.Commit), "the branch holds the snapshot alone")
	assert.NotEqual(t, appended.Commit, single.Commit)

	// the same source, checked out from another ref, gives the same commit, so a repeated job pushes nothing
	run(t, git.With(source), "checkout", "--quiet", "--detach")
	again, err := Publish(ctx, git, remote, "release", PublishOptions{Dir: source, SingleCommit: true})
	require.NoError(t, err)
	assert.False(t, again.Changed)
	assert.Equal(t, single.Commit, again.Commit)
}

func TestPublishAsksBeforeEachPush(t *testing.T) {
	ctx := context.Background()
	git, remote, source := publishFixture(t)
	first, err := Publish(ctx, git, remote, "release", PublishOptions{Dir: source})
	require.NoError(t, err)

	asked := 0
	unchanged, err := Publish(ctx, git, remote, "release", PublishOptions{Dir: source, BeforePush: func(context.Context) error {
		asked++
		return nil
	}})
	require.NoError(t, err)
	assert.False(t, unchanged.Changed)
	assert.Zero(t, asked, "a snapshot the branch already holds needs no push, so nothing is asked")

	writeFile(t, source, "pom.xml", "<project version='2'/>")
	commitAll(t, git.With(source), "Bump version")
	refused := errors.New("pipeline busy")
	_, err = Publish(ctx, git, remote, "release", PublishOptions{Dir: source, BeforePush: func(context.Context) error { return refused }})
	assert.ErrorIs(t, err, refused)
	assert.Equal(t, first.Commit, tip(t, git, remote, "release"), "a refused push leaves the branch as it was")

	// another job publishes right before the first push, so the push is refused and repeated on the new tip
	other := t.TempDir()
	run(t, git.With(other), "clone", "--quiet", "--branch", "release", remote, ".")
	writeFile(t, other, "README.md", "published by another job")
	commitAll(t, git.With(other), "Another job")
	asked = 0
	published, err := Publish(ctx, git, remote, "release", PublishOptions{Dir: source, Retries: 1, BeforePush: func(context.Context) error {
		asked++
		if asked == 1 {
			run(t, git.With(other), "push", "--quiet", "origin", "HEAD:refs/heads/release")
		}
		return nil
	}})
	require.NoError(t, err)
	assert.True(t, published.Changed)
	assert.Equal(t, 2, asked, "each push is asked for, also the one repeated on the new tip")
	assert.Equal(t, published.Commit, tip(t, git, remote, "release"))
}

func TestPublishRefusesInvalidBranch(t *testing.T) {
	git, remote, source := publishFixture(t)
	for _, branch := range []string{"", "--force", "bad..name", "refs/heads/x y"} {
		_, err := Publish(context.Background(), git, remote, branch, PublishOptions{Dir: source})
		assert.ErrorContains(t, err, "not valid", branch)
	}
}

func TestPublishTellsRefusedAccess(t *testing.T) {
	git, _, source := publishFixture(t)
	err := remoteError("https://git.example.com/repo", &gitx.Error{Command: "ls-remote", Stderr: "fatal: Authentication failed for 'https://git.example.com/repo/'"})
	var auth *PublishAuthError
	require.ErrorAs(t, err, &auth)
	assert.Contains(t, err.Error(), "Access Repo Info")
	_, err = Publish(context.Background(), git, filepath.Join(t.TempDir(), "missing.git"), "main", PublishOptions{Dir: source})
	assert.Error(t, err)
	assert.NotErrorAs(t, err, &auth, "a missing remote is not an access problem")
}

// publishFixture is git isolated from the user's configuration, an empty remote and a source repository with one commit.
func publishFixture(t *testing.T) (gitx.Git, string, string) {
	t.Helper()
	home := t.TempDir()
	git := gitx.Git{Env: []string{
		"HOME=" + home, "XDG_CONFIG_HOME=" + home, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
	}}
	remote := filepath.Join(t.TempDir(), "remote.git")
	run(t, git, "init", "--quiet", "--bare", remote)
	source := t.TempDir()
	run(t, git.With(source), "init", "--quiet")
	writeFile(t, source, "pom.xml", "<project/>")
	writeFile(t, source, "core/src/App.java", "class App {}")
	commitAll(t, git.With(source), "Initial import")
	return git, remote, source
}

func run(t *testing.T, git gitx.Git, args ...string) string {
	t.Helper()
	output, err := git.Run(context.Background(), args...)
	require.NoError(t, err)
	return output
}

func commitAll(t *testing.T, git gitx.Git, message string) {
	t.Helper()
	run(t, git, "add", "-A")
	run(t, git, "commit", "--quiet", "--no-gpg-sign", "-m", message)
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	file := filepath.Join(dir, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
	require.NoError(t, os.WriteFile(file, []byte(content), 0o644))
}

func tip(t *testing.T, git gitx.Git, remote, branch string) string {
	t.Helper()
	return strings.TrimSpace(run(t, git.With(remote), "rev-parse", "refs/heads/"+branch))
}

// parents is the commit followed by its parents, as the remote has them.
func parents(t *testing.T, git gitx.Git, remote, commit string) []string {
	t.Helper()
	return strings.Fields(run(t, git.With(remote), "rev-list", "--parents", "-n", "1", commit))
}

func message(t *testing.T, git gitx.Git, remote, commit string) string {
	t.Helper()
	return run(t, git.With(remote), "log", "-1", "--format=%B", commit)
}
