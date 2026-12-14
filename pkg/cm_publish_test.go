package pkg_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg/cm"
)

func TestCloudManagerRepositories(t *testing.T) {
	t.Parallel()
	manager := newFakeCloudManager(t, nil).aem(t).CloudManager()

	_, repositories, err := manager.Repositories(context.Background())
	require.NoError(t, err)
	require.Len(t, repositories, 2)
	assert.Equal(t, "https://git.cloudmanager.adobe.com/acme/acme-site/", repositories[0].RepositoryURL)
	assert.True(t, repositories[0].Hosted())
	assert.False(t, repositories[1].Hosted(), "Bring Your Own Git")

	repository, branch, err := manager.FindRepository(context.Background(), "")
	require.NoError(t, err)
	assert.Equal(t, "acme-site", repository.Name, "the repository the default pipeline builds")
	assert.Equal(t, "main", branch)
}

func TestCloudManagerPublishTarget(t *testing.T) {
	t.Parallel()
	manager := newFakeCloudManager(t, nil).aem(t).CloudManager()
	ctx := context.Background()

	repository, branch, err := manager.PublishTarget(ctx, "", "")
	require.NoError(t, err)
	assert.Equal(t, "acme-site", repository.Name)
	assert.Equal(t, "main", branch, "the branch the pipeline builds")

	_, branch, err = manager.PublishTarget(ctx, "", "aemc-test")
	require.NoError(t, err)
	assert.Equal(t, "aemc-test", branch, "a branch given replaces the pipeline's")

	_, branch, err = manager.PublishTarget(ctx, "acme-site", "develop")
	require.NoError(t, err)
	assert.Equal(t, "develop", branch)

	_, _, err = manager.PublishTarget(ctx, "7", "")
	assert.ErrorContains(t, err, "'--branch'", "a repository named alone has no branch")

	_, _, err = manager.PublishTarget(ctx, "acme-external", "main")
	assert.ErrorContains(t, err, "Bring Your Own Git")

	manager.Pipeline = "Tag Deploy"
	_, _, err = manager.PublishTarget(ctx, "", "")
	assert.ErrorContains(t, err, "builds tag 'v1.0'")

	manager.Pipeline = "Config Deploy"
	_, _, err = manager.PublishTarget(ctx, "", "")
	assert.ErrorContains(t, err, "builds no code from git")
}

func TestCloudManagerRunCommitRefusesAnotherCommit(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath: executionReplies("building-commit"),
	})
	_, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyAttach, Commit: "1234567"})
	assert.Equal(t, cm.ExitStatusBusy, exitStatus(err))
	assert.ErrorContains(t, err, "it builds commit 'c0ffee00c0ffee00c0ffee00c0ffee00c0ffee00', not '1234567'")

	_, err = f.run(cm.RunOptions{IfBusy: cm.IfBusyFail, Commit: "1234567"})
	assert.Equal(t, cm.ExitStatusBusy, exitStatus(err))
	assert.ErrorContains(t, err, "it builds commit 'c0ffee00c0ffee00c0ffee00c0ffee00c0ffee00', not '1234567'", "a push queued before is not this run's")

	run, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyAttach, Commit: "c0ffee00"})
	require.NoError(t, err, "an abbreviated commit matches")
	assert.False(t, run.Started)
}

func TestCloudManagerRunCommitSuperseded(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath:          {{status: http.StatusNotFound}},
		"PUT " + cmExecutionPath:          started(),
		"GET " + cmExecutionPath + "/500": executionReplies("building", "building-commit", "finished"),
	})
	run, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyFail, Commit: "1234567"})
	require.NoError(t, err)
	until, err := cm.ParseExecutionUntil("finished")
	require.NoError(t, err)
	_, err = f.manager.AwaitExecution(context.Background(), f.client, *f.pipeline, *run.Execution, cm.AwaitOptions{
		Until: until, Timeout: time.Minute, Watch: cm.NewCommitGuard("1234567").Watch,
	})
	var mismatch *cm.CommitMismatchError
	require.ErrorAs(t, err, &mismatch)
	assert.Equal(t, cm.ExitStatusFailed, exitStatus(err))
	assert.ErrorContains(t, err, "superseded")
}

func TestCloudManagerRunCommitFollowsItsBuild(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath: executionReplies("building-commit"),
	})
	for _, ifBusy := range []string{cm.IfBusyFail, cm.IfBusyAttachOwn, cm.IfBusyCancel} {
		run, err := f.run(cm.RunOptions{IfBusy: ifBusy, Commit: "c0ffee00"})
		require.NoError(t, err, "an execution building the commit is this run's, with '--if-busy %s' too", ifBusy)
		assert.False(t, run.Started)
	}
}

func TestCloudManagerRunCommitFollowsStartOnCommit(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath: executionReplies("building", "building-other"),
	})
	_, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyFail, Commit: "1234567"})
	assert.Equal(t, cm.ExitStatusBusy, exitStatus(err), "someone else's manual execution is not this run's")

	run, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyFail, Commit: "1234567"})
	require.NoError(t, err, "the push started the execution; its commit is checked once known")
	assert.False(t, run.Started)
}
