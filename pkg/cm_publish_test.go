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
		"GET " + cmExecutionPath: executionReplies("building-colleague", "building-other"),
	})
	_, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyFail, Commit: "1234567"})
	assert.Equal(t, cm.ExitStatusBusy, exitStatus(err), "someone else's manual execution is not this run's")

	run, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyFail, Commit: "1234567"})
	require.NoError(t, err, "the push started the execution; its commit is checked once known")
	assert.False(t, run.Started)
}

func TestCloudManagerRunCommitFollowsOwnStart(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath: executionReplies("building"),
	})
	run, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyFail, Commit: "1234567"})
	require.NoError(t, err, "a retried job follows what its first attempt started; its commit is checked once known")
	assert.False(t, run.Started)
	assert.Zero(t, f.fake.count("PUT "+cmExecutionPath))
}

func TestCloudManagerBeforePublish(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	idleFixture := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: idle()})
	awaited, err := idleFixture.manager.BeforePublish(ctx, idleFixture.client, *idleFixture.pipeline, cm.RunOptions{IfBusy: cm.IfBusyFail})
	require.NoError(t, err)
	assert.False(t, awaited)

	for _, busy := range []string{"building", "building-other"} {
		for _, ifBusy := range []string{cm.IfBusyFail, cm.IfBusyAttach, cm.IfBusyAttachOwn} {
			f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: executionReplies(busy)})
			_, err := f.manager.BeforePublish(ctx, f.client, *f.pipeline, cm.RunOptions{IfBusy: ifBusy})
			assert.Equal(t, cm.ExitStatusBusy, exitStatus(err), "a running execution cannot build what is not pushed yet (%s, '--if-busy %s')", busy, ifBusy)
			assert.ErrorContains(t, err, "nothing was pushed")
			assert.ErrorContains(t, err, "'--if-busy cancel'")
		}
	}

	wait := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath:          append(executionReplies("building-other"), idle()...),
		"GET " + cmExecutionPath + "/500": executionReplies("building-other", "finished"),
	})
	awaited, err = wait.manager.BeforePublish(ctx, wait.client, *wait.pipeline, cm.RunOptions{IfBusy: cm.IfBusyWait})
	require.NoError(t, err)
	assert.True(t, awaited)
	assert.Equal(t, 2, wait.fake.count("GET "+cmExecutionPath+"/500"), "the push waits until the running execution has ended")

	for _, busy := range []string{"building", "building-other"} {
		cancel := "PUT " + cmStepPath("2") + "/cancel"
		f := newCMFixture(t, map[string][]cmReply{
			"GET " + cmExecutionPath:          executionReplies(busy),
			cancel:                            {{status: http.StatusAccepted}},
			"GET " + cmExecutionPath + "/500": executionReplies(busy, "cancelled"),
		})
		awaited, err := f.manager.BeforePublish(ctx, f.client, *f.pipeline, cm.RunOptions{IfBusy: cm.IfBusyCancel})
		require.NoError(t, err)
		assert.True(t, awaited)
		assert.Equal(t, 1, f.fake.count(cancel), "the running execution builds an older snapshot, so it is cancelled before pushing (%s)", busy)
		assert.Equal(t, 2, f.fake.count("GET "+cmExecutionPath+"/500"), "the push waits until the cancelled execution has ended")
	}
}
