package pkg_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg/cm"
)

func cmStepPath(step string) string { return cmExecutionPath + "/500/phase/p/step/" + step }

func fixtureExecution(t *testing.T, file string) cm.Execution {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(cmFixtures, "execution", file+".json"))
	require.NoError(t, err)
	var execution cm.Execution
	require.NoError(t, json.Unmarshal(data, &execution))
	return execution
}

func step(t *testing.T, value string) *cm.StepSelector {
	t.Helper()
	selector, err := cm.ParseStepSelector(value)
	require.NoError(t, err)
	return &selector
}

func (f cmFixture) decide(t *testing.T, file string, opts cm.DecideOptions) (cm.StepDecided, error) {
	t.Helper()
	return f.manager.Decide(context.Background(), f.client, *f.pipeline, fixtureExecution(t, file), opts)
}

func TestCloudManagerAdvanceApproval(t *testing.T) {
	t.Parallel()
	advance := "PUT " + cmStepPath("3") + "/advance"
	f := newCMFixture(t, map[string][]cmReply{advance: {{status: http.StatusAccepted}}})

	decided, err := f.decide(t, "approval-waiting", cm.DecideOptions{Decision: cm.DecisionAdvance})
	require.NoError(t, err)
	assert.True(t, decided.Changed)
	assert.Equal(t, "approval:prod", decided.Step.Label())
	assert.JSONEq(t, `{"approved": true}`, f.fake.bodiesOf(advance)[0])
}

func TestCloudManagerAdvanceRepeated(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, nil)

	decided, err := f.decide(t, "approval-approved", cm.DecideOptions{Decision: cm.DecisionAdvance, Step: step(t, "approval")})
	require.NoError(t, err)
	assert.False(t, decided.Changed, "a repeated job finds its approval given")
	assert.Zero(t, f.fake.count("PUT "+cmStepPath("3")+"/advance"))

	_, err = f.decide(t, "approval-approved", cm.DecideOptions{Decision: cm.DecisionAdvance})
	assert.ErrorContains(t, err, "name the step with '--step'", "without a step it cannot be told what was advanced")
}

func TestCloudManagerAdvanceRefusals(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, nil)

	_, err := f.decide(t, "approval-waiting", cm.DecideOptions{Decision: cm.DecisionAdvance, Step: step(t, "deploy:prod")})
	assert.ErrorContains(t, err, "step 'deploy:prod' of execution '500' does not wait yet")
	_, err = f.decide(t, "approval-waiting", cm.DecideOptions{Decision: cm.DecisionAdvance, Step: step(t, "managed")})
	assert.ErrorContains(t, err, "has no step 'managed'")
	_, err = f.decide(t, "approval-rejected", cm.DecideOptions{Decision: cm.DecisionAdvance, Step: step(t, "approval")})
	assert.Equal(t, cm.ExitStatusCancelled, exitStatus(err), "a rejected approval cannot be given")
	_, err = f.decide(t, "schedule-waiting", cm.DecideOptions{Decision: cm.DecisionAdvance, ScheduleAt: time.Now().Add(-time.Minute)})
	assert.ErrorContains(t, err, "which has passed")
	_, err = f.decide(t, "approval-waiting", cm.DecideOptions{Decision: cm.DecisionAdvance, ScheduleAt: time.Now().Add(time.Hour)})
	assert.ErrorContains(t, err, "applies to advancing a schedule step, not to step 'approval:prod'")
}

// Bodies as Adobe's API guide "Advancing and Cancelling Steps" defines them.
func TestCloudManagerAdvanceSchedule(t *testing.T) {
	t.Parallel()
	advance := "PUT " + cmStepPath("3") + "/advance"
	f := newCMFixture(t, map[string][]cmReply{advance: {{status: http.StatusAccepted}}})

	decided, err := f.decide(t, "schedule-waiting", cm.DecideOptions{Decision: cm.DecisionAdvance, Step: step(t, "schedule")})
	require.NoError(t, err)
	assert.True(t, decided.Changed)
	assert.JSONEq(t, `{"type": "IMMEDIATE"}`, f.fake.bodiesOf(advance)[0], "without a time, the deployment starts now")

	at := time.Date(2099, 12, 24, 18, 0, 0, 0, time.FixedZone("CET", 3600))
	_, err = f.decide(t, "schedule-waiting", cm.DecideOptions{Decision: cm.DecisionAdvance, ScheduleAt: at})
	require.NoError(t, err)
	assert.JSONEq(t, `{"type": "SCHEDULED", "schedule": "2099-12-24T17:00:00.000Z"}`, f.fake.bodiesOf(advance)[1])
}

func TestCloudManagerAdvanceQualityGate(t *testing.T) {
	t.Parallel()
	advance := "PUT " + cmStepPath("2") + "/advance"
	f := newCMFixture(t, map[string][]cmReply{advance: {{status: http.StatusAccepted}}})

	_, err := f.decide(t, "quality-waiting", cm.DecideOptions{Decision: cm.DecisionAdvance})
	assert.ErrorContains(t, err, "coverage (55 GTE 60); add '--override-metrics'", "metrics are overridden only on request")
	assert.Zero(t, f.fake.count(advance))

	_, err = f.decide(t, "quality-waiting", cm.DecideOptions{Decision: cm.DecisionAdvance, OverrideMetrics: true})
	require.NoError(t, err)
	assert.JSONEq(t, `{"metrics": [{"id": "1", "severity": "important", "passed": false, "override": true, "actualValue": "55",
		"expectedValue": "60", "comparator": "GTE", "kpi": "coverage", "category": "testCoverage"}]}`, f.fake.bodiesOf(advance)[0],
		"only failed important metrics are overridden, sent back as read")
}

func TestCloudManagerCancel(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"PUT " + cmStepPath("4") + "/advance": {{status: http.StatusAccepted}},
		"PUT " + cmStepPath("3") + "/cancel":  {{status: http.StatusAccepted}},
		"PUT " + cmStepPath("2") + "/cancel":  {{status: http.StatusAccepted}},
	})

	_, err := f.decide(t, "deploy-paused", cm.DecideOptions{Decision: cm.DecisionCancel})
	require.NoError(t, err)
	assert.JSONEq(t, `{"resume": false}`, f.fake.bodiesOf("PUT " + cmStepPath("4") + "/advance")[0], "a paused deployment is stopped through its advance link")

	_, err = f.decide(t, "approval-waiting", cm.DecideOptions{Decision: cm.DecisionCancel, Step: step(t, "approval")})
	require.NoError(t, err)
	assert.JSONEq(t, `{"approved": false}`, f.fake.bodiesOf("PUT " + cmStepPath("3") + "/cancel")[0])

	_, err = f.decide(t, "building", cm.DecideOptions{Decision: cm.DecisionCancel})
	require.NoError(t, err)
	assert.JSONEq(t, `{"cancel": true}`, f.fake.bodiesOf("PUT " + cmStepPath("2") + "/cancel")[0], "the running step is cancelled")

	decided, err := f.decide(t, "cancelled", cm.DecideOptions{Decision: cm.DecisionCancel})
	require.NoError(t, err)
	assert.False(t, decided.Changed, "an ended execution has nothing to cancel")
}

func TestCloudManagerDecisionAnswerLost(t *testing.T) {
	t.Parallel()
	advance := "PUT " + cmStepPath("3") + "/advance"
	read := "GET " + cmExecutionPath + "/500"

	lost := newCMFixture(t, map[string][]cmReply{advance: {{drop: true}}, read: executionReplies("approval-approved")})
	decided, err := lost.decide(t, "approval-waiting", cm.DecideOptions{Decision: cm.DecisionAdvance})
	require.NoError(t, err)
	assert.True(t, decided.Changed, "the approval arrived though its answer was lost")
	assert.Equal(t, 1, lost.fake.count(advance), "a decision is not sent twice")

	refused := newCMFixture(t, map[string][]cmReply{advance: {{status: http.StatusBadRequest}}, read: executionReplies("approval-approved")})
	decided, err = refused.decide(t, "approval-waiting", cm.DecideOptions{Decision: cm.DecisionAdvance})
	require.NoError(t, err)
	assert.False(t, decided.Changed, "someone else approved meanwhile")

	failed := newCMFixture(t, map[string][]cmReply{advance: {{status: http.StatusBadRequest, body: `{"title":"step is not waiting"}`}}, read: executionReplies("approval-waiting")})
	_, err = failed.decide(t, "approval-waiting", cm.DecideOptions{Decision: cm.DecisionAdvance})
	assert.ErrorContains(t, err, "step is not waiting", "a refusal that changed nothing is reported")
}

func TestCloudManagerDecisionOwnBody(t *testing.T) {
	t.Parallel()
	advance := "PUT " + cmStepPath("4") + "/advance"
	f := newCMFixture(t, map[string][]cmReply{advance: {{status: http.StatusAccepted}}})

	_, err := f.decide(t, "deploy-paused", cm.DecideOptions{Decision: cm.DecisionCancel, Body: map[string]any{"resume": false, "reason": "new"}})
	require.NoError(t, err)
	assert.JSONEq(t, `{"resume": false, "reason": "new"}`, f.fake.bodiesOf(advance)[0], "a body of one's own goes through the link the step needs")
}

func TestCloudManagerRunCancelsBusy(t *testing.T) {
	t.Parallel()
	cancel := "PUT " + cmStepPath("2") + "/cancel"
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath:          append(executionReplies("building-other"), idle()...),
		cancel:                            {{status: http.StatusAccepted}},
		"GET " + cmExecutionPath + "/500": executionReplies("building-other", "cancelled"),
		"PUT " + cmExecutionPath:          started(),
	})

	run, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyCancel})
	require.NoError(t, err)
	assert.True(t, run.Started)
	assert.JSONEq(t, `{"cancel": true}`, f.fake.bodiesOf(cancel)[0])
	assert.Equal(t, 2, f.fake.count("GET "+cmExecutionPath+"/500"), "the start waits until the cancelled execution has ended")

	own := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: executionReplies("building")})
	run, err = own.run(cm.RunOptions{IfBusy: cm.IfBusyCancel, Ref: "main"})
	require.NoError(t, err)
	assert.False(t, run.Started, "a repeated job follows what its first attempt started instead of cancelling it")
	assert.Zero(t, own.fake.count(cancel))
}

func TestCloudManagerAutoAdvance(t *testing.T) {
	t.Parallel()
	advance := "PUT " + cmStepPath("3") + "/advance"
	f := newCMFixture(t, map[string][]cmReply{
		advance:                           {{status: http.StatusAccepted}},
		"GET " + cmExecutionPath + "/500": executionReplies("approval-waiting", "finished"),
	})
	ctx := context.Background()
	finished, _ := cm.ParseExecutionUntil("finished")
	advancer, err := f.manager.NewAutoAdvancer(ctx, f.client, *f.pipeline, []cm.StepSelector{*step(t, "approval")}, false, finished)
	require.NoError(t, err)

	execution, err := f.manager.AwaitExecution(ctx, f.client, *f.pipeline, fixtureExecution(t, "approval-waiting"), cm.AwaitOptions{Until: finished, Timeout: time.Minute, Watch: advancer.Watch})
	require.NoError(t, err)
	assert.Equal(t, "FINISHED", execution.Status)
	assert.Equal(t, 1, f.fake.count(advance), "a step still shown waiting after its approval is not approved again")
	assert.True(t, advancer.Advanced(), "an advanced step is a change the command reports")
	var none *cm.AutoAdvancer
	assert.False(t, none.Advanced(), "without '--auto-advance' nothing is advanced")
	assert.NoError(t, none.Watch(*execution))

	for _, until := range []string{"waiting", "step=approval:prod"} {
		parsed, _ := cm.ParseExecutionUntil(until)
		_, err = f.manager.NewAutoAdvancer(ctx, f.client, *f.pipeline, []cm.StepSelector{*step(t, "approval")}, false, parsed)
		assert.ErrorContains(t, err, "cannot be awaited", until)
	}
}

func TestCloudManagerCancelWaitsForRunningStep(t *testing.T) {
	t.Parallel()
	cancel := "PUT " + cmStepPath("2") + "/cancel"
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath + "/500": executionReplies("building"),
		cancel:                            {{status: http.StatusAccepted}},
	})

	_, err := f.decide(t, "not-started", cm.DecideOptions{Decision: cm.DecisionCancel})
	var notRunning *cm.StepNotRunningError
	assert.ErrorAs(t, err, &notRunning, "no step runs right after the start")

	decided, err := f.manager.CancelExecution(context.Background(), f.client, *f.pipeline, fixtureExecution(t, "not-started"), time.Minute)
	require.NoError(t, err)
	assert.True(t, decided.Changed)
	assert.Equal(t, 1, f.fake.count(cancel), "the step is cancelled once it runs")
}

func TestCloudManagerAdvanceRunningStep(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, nil)

	_, err := f.decide(t, "deploying", cm.DecideOptions{Decision: cm.DecisionAdvance, Step: step(t, "deploy:dev")})
	assert.ErrorContains(t, err, "does not wait yet", "a deployment runs before it pauses, so running tells nothing about a decision")
}

func TestCloudManagerAutoAdvanceRetriesPassingFailure(t *testing.T) {
	t.Parallel()
	advance := "PUT " + cmStepPath("3") + "/advance"
	f := newCMFixture(t, map[string][]cmReply{
		advance:                           {{status: http.StatusBadGateway}, {status: http.StatusAccepted}},
		"GET " + cmExecutionPath + "/500": executionReplies("approval-waiting", "approval-waiting", "finished"),
	})
	ctx := context.Background()
	finished, _ := cm.ParseExecutionUntil("finished")
	advancer, err := f.manager.NewAutoAdvancer(ctx, f.client, *f.pipeline, []cm.StepSelector{*step(t, "approval")}, false, finished)
	require.NoError(t, err)

	execution, err := f.manager.AwaitExecution(ctx, f.client, *f.pipeline, fixtureExecution(t, "approval-waiting"), cm.AwaitOptions{Until: finished, Timeout: time.Minute, Watch: advancer.Watch})
	require.NoError(t, err, "a passing failure of the approval does not end the wait")
	assert.Equal(t, "FINISHED", execution.Status)
	assert.Equal(t, 2, f.fake.count(advance))
}
