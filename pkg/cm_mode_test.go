package pkg_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg/cm"
)

func TestCloudManagerRunMode(t *testing.T) {
	t.Parallel()
	emergency := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: idle(), "PUT " + cmExecutionPath: started()})
	run, err := emergency.run(cm.RunOptions{IfBusy: cm.IfBusyFail, Mode: cm.ModeEmergency})
	require.NoError(t, err)
	assert.True(t, run.Started)
	assert.Equal(t, "pipelineExecutionMode=EMERGENCY", emergency.fake.lastRequest().URL.RawQuery)

	normal := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: idle(), "PUT " + cmExecutionPath: started()})
	_, err = normal.run(cm.RunOptions{IfBusy: cm.IfBusyFail})
	require.NoError(t, err)
	assert.Empty(t, normal.fake.lastRequest().URL.RawQuery, "without a mode Cloud Manager picks its own")
}

func TestCloudManagerParseMode(t *testing.T) {
	t.Parallel()
	mode, err := cm.ParseMode("emergency")
	require.NoError(t, err)
	assert.Equal(t, cm.ModeEmergency, mode)

	_, err = cm.ParseMode("EMERGENCY")
	assert.ErrorContains(t, err, "must be one of: normal, emergency")
}

// A program without emergency mode refuses the start: the ref goes back at once and the reason is told. The answer is the one
// an AEM as a Cloud Service program gave.
func TestCloudManagerRunModeRefused(t *testing.T) {
	t.Parallel()
	refused := map[string][]cmReply{
		"GET " + cmExecutionPath:  idle(),
		"PATCH " + cmPipelinePath: {{file: "program/1/pipeline/10"}},
		"PUT " + cmExecutionPath: {{status: http.StatusBadRequest, body: `{"type":"http://ns.adobe.com/adobecloud/generic-exception","status":400,"title":"Generic error",` +
			`"errors":["Application=1 is not AMS and Emergency Mode is supported for AMS programs only."]}`}},
	}
	f := newCMFixture(t, refused)
	run, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyFail, Mode: cm.ModeEmergency, Ref: "release/1.2", RefRestore: cm.RefRestorePrevious})
	assert.ErrorContains(t, err, "Emergency Mode is supported for AMS programs only")
	assert.ErrorContains(t, err, "Customer Success Engineer")
	assert.True(t, run.RefRestored)

	normal := newCMFixture(t, refused)
	_, err = normal.run(cm.RunOptions{IfBusy: cm.IfBusyFail})
	assert.NotContains(t, err.Error(), "Customer Success Engineer", "the hint is about the mode asked for")
}

func TestCloudManagerRunModeAttach(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: executionReplies("building-normal")})
	_, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyAttachOwn, Mode: cm.ModeEmergency})
	assert.Equal(t, cm.ExitStatusBusy, exitStatus(err))
	assert.ErrorContains(t, err, "it runs in normal mode, not in emergency mode")

	run, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyAttachOwn, Mode: cm.ModeNormal})
	require.NoError(t, err)
	assert.False(t, run.Started)

	unknown := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: executionReplies("building")})
	run, err = unknown.run(cm.RunOptions{IfBusy: cm.IfBusyAttachOwn, Mode: cm.ModeEmergency})
	require.NoError(t, err, "an execution that tells no mode is followed")
	assert.False(t, run.Started)
	assert.Zero(t, f.fake.count("PUT "+cmExecutionPath)+unknown.fake.count("PUT "+cmExecutionPath))
}

func TestCloudManagerRunModeCommitNotFollowed(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: executionReplies("building-normal")})
	_, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyFail, Commit: "1234567", Mode: cm.ModeEmergency})
	assert.Equal(t, cm.ExitStatusBusy, exitStatus(err), "an execution of the commit in another mode is not this run's")
	assert.Zero(t, f.fake.count("PUT "+cmExecutionPath))
}

func TestCloudManagerRunModeLostStartNotAdopted(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath: {{status: http.StatusNotFound}, {file: "execution/building-normal"}},
		"PUT " + cmExecutionPath: {{drop: true}},
	})
	_, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyFail, Mode: cm.ModeEmergency})
	assert.ErrorContains(t, err, "cannot tell whether pipeline 'Dev Deploy' started")
}

func TestCloudManagerRunModeCancelsOwnInOtherMode(t *testing.T) {
	t.Parallel()
	cancel := "PUT " + cmStepPath("2") + "/cancel"
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath:          append(executionReplies("building-normal"), idle()...),
		cancel:                            {{status: http.StatusAccepted}},
		"GET " + cmExecutionPath + "/500": executionReplies("building-normal", "cancelled"),
		"PUT " + cmExecutionPath:          started(),
	})
	run, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyCancel, Mode: cm.ModeEmergency})
	require.NoError(t, err)
	assert.True(t, run.Started)
	assert.Equal(t, 1, f.fake.count(cancel), "its own execution in another mode is replaced, not followed")
}

func TestCloudManagerBeforePublishModeOnCommit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: idle()})
	pipeline := *f.pipeline
	pipeline.Trigger = cm.TriggerOnCommit

	_, err := f.manager.BeforePublish(ctx, f.client, pipeline, cm.RunOptions{IfBusy: cm.IfBusyFail, Mode: cm.ModeEmergency})
	assert.ErrorContains(t, err, "a push starts it")
	assert.ErrorContains(t, err, "nothing was pushed")

	_, err = f.manager.BeforePublish(ctx, f.client, pipeline, cm.RunOptions{IfBusy: cm.IfBusyFail})
	require.NoError(t, err)
}
