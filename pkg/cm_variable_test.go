package pkg_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg"
	"github.com/wttech/aemc/pkg/cm"
)

const cmVariablesPath = "/api/program/1/environment/100/variables"

type variableFixture struct {
	fake    *fakeCloudManager
	manager *pkg.CloudManager
	client  *cm.Client
	scope   cm.VariableScope
}

// newVariableFixture reads the variables of the ready environment 'acme-dev'.
func newVariableFixture(t *testing.T, replies map[string][]cmReply) variableFixture {
	t.Helper()
	fake := newFakeCloudManager(t, replies)
	manager := fake.aem(t).CloudManager()
	client, scope, err := manager.EnvironmentVariables(context.Background(), "", "acme-dev")
	require.NoError(t, err)
	return variableFixture{fake: fake, manager: manager, client: client, scope: scope}
}

func (f variableFixture) current(t *testing.T) []cm.Variable {
	t.Helper()
	variables, err := f.client.Variables(context.Background(), f.scope.Links)
	require.NoError(t, err)
	return variables
}

func (f variableFixture) apply(plan cm.VariablePlan, await bool) ([]cm.Variable, error) {
	return f.manager.ApplyVariables(context.Background(), f.client, f.scope, plan, await, time.Second)
}

func (f variableFixture) patched(t *testing.T) [][]map[string]string {
	t.Helper()
	var sent [][]map[string]string
	for _, body := range f.fake.bodiesOf("PATCH " + cmVariablesPath) {
		var updates []map[string]string
		require.NoError(t, json.Unmarshal([]byte(body), &updates))
		sent = append(sent, updates)
	}
	return sent
}

func noContent() []cmReply { return []cmReply{{status: http.StatusNoContent}} }

func TestCloudManagerVariablesList(t *testing.T) {
	t.Parallel()
	f := newVariableFixture(t, nil)
	variables := f.current(t)
	require.Len(t, variables, 3)
	assert.Equal(t, cm.Variable{Name: "API_HOST", Value: "api.example.com", Type: cm.VariableString, Service: "author", Status: "ready"}, variables[0])
	assert.Equal(t, "publish", variables[1].Service, "one name may be set per service")
	assert.True(t, variables[2].Secret())
	assert.Empty(t, variables[2].Value, "Cloud Manager returns no secret value")

	_, pipeline, err := f.manager.PipelineVariables(context.Background(), "", "")
	require.NoError(t, err)
	pipelineVariables, err := f.client.Variables(context.Background(), pipeline.Links)
	require.NoError(t, err)
	assert.Equal(t, "MAVEN_OPTS", pipelineVariables[0].Name)
}

func TestCloudManagerVariablesSaveSendsOnlyDifferences(t *testing.T) {
	t.Parallel()
	f := newVariableFixture(t, map[string][]cmReply{"PATCH " + cmVariablesPath: noContent()})
	plan, err := f.scope.PlanSave(f.current(t), []cm.Variable{
		{Name: "API_HOST", Value: "api.example.com", Service: "author"},        // unchanged
		{Name: "API_HOST", Value: "cdn2.example.com", Service: "publish"},      // changed on one service only
		{Name: "API_TOKEN", Value: "s3cret", Type: cm.VariableSecret},          // existing secret, kept
		{Name: "FEATURE_FLAGS", Value: "search,chat", Type: cm.VariableString}, // new
	}, false)
	require.NoError(t, err)
	assert.Len(t, plan.Unchanged, 1)
	assert.Len(t, plan.Kept, 1)

	_, err = f.apply(plan, false)
	require.NoError(t, err)
	assert.Equal(t, [][]map[string]string{{
		{"name": "API_HOST", "value": "cdn2.example.com", "type": "string", "service": "publish"},
		{"name": "FEATURE_FLAGS", "value": "search,chat", "type": "string"},
	}}, f.patched(t), "one request with the differences, the secret left out")
}

func TestCloudManagerVariablesSaveUnchangedSendsNothing(t *testing.T) {
	t.Parallel()
	f := newVariableFixture(t, nil)
	plan, err := f.scope.PlanSave(f.current(t), []cm.Variable{
		{Name: "API_HOST", Value: "api.example.com", Service: "author"},
		{Name: "API_TOKEN", Value: "s3cret", Type: cm.VariableSecret},
	}, false)
	require.NoError(t, err)
	variables, err := f.apply(plan, false)
	require.NoError(t, err)
	assert.Len(t, variables, 3)
	assert.Zero(t, f.fake.count("PATCH "+cmVariablesPath))
}

func TestCloudManagerVariablesSaveForceOverwritesSecret(t *testing.T) {
	t.Parallel()
	f := newVariableFixture(t, map[string][]cmReply{"PATCH " + cmVariablesPath: noContent()})
	plan, err := f.scope.PlanSave(f.current(t), []cm.Variable{{Name: "API_TOKEN", Value: "s3cret", Type: cm.VariableSecret}}, true)
	require.NoError(t, err)
	_, err = f.apply(plan, false)
	require.NoError(t, err)
	assert.Equal(t, [][]map[string]string{{{"name": "API_TOKEN", "value": "s3cret", "type": "secretString"}}}, f.patched(t))
}

func TestCloudManagerVariablesSaveRefusesWholeBatch(t *testing.T) {
	t.Parallel()
	f := newVariableFixture(t, nil)
	current := f.current(t)
	_, err := f.scope.PlanSave(current, []cm.Variable{
		{Name: "FEATURE_FLAGS", Value: "search"},
		{Name: "API_HOST", Value: "s3cret", Type: cm.VariableSecret, Service: "author"},
	}, false)
	assert.ErrorContains(t, err, "nothing saved")
	assert.ErrorContains(t, err, "delete it first", "Cloud Manager changes no type")

	_, err = f.scope.PlanSave(current, []cm.Variable{{Name: "API_HOST", Value: "", Service: "author"}}, false)
	assert.ErrorContains(t, err, "variable delete", "an empty value would delete")

	_, err = f.scope.PlanSave(current, []cm.Variable{{Name: "A_B", Value: "1"}, {Name: "A_B", Value: "2"}}, false)
	assert.ErrorContains(t, err, "more than once")
}

func TestCloudManagerVariablesDelete(t *testing.T) {
	t.Parallel()
	f := newVariableFixture(t, map[string][]cmReply{"PATCH " + cmVariablesPath: noContent()})
	plan := f.scope.PlanDelete(f.current(t), []cm.Variable{{Name: "API_HOST", Service: "publish"}, {Name: "MISSING"}})
	assert.Equal(t, []cm.Variable{{Name: "MISSING"}}, plan.Unchanged, "an absent variable is skipped")
	_, err := f.apply(plan, false)
	require.NoError(t, err)
	assert.Equal(t, [][]map[string]string{{{"name": "API_HOST", "value": "", "type": "string", "service": "publish"}}}, f.patched(t),
		"an empty value for the one service deletes")
}

func TestCloudManagerVariablesNeedReadyEnvironment(t *testing.T) {
	t.Parallel()
	f := newVariableFixture(t, nil)
	plan := cm.VariablePlan{Changes: []cm.Variable{{Name: "FEATURE_FLAGS", Value: "search"}}}

	hibernated := f
	_, hibernated.scope, _ = f.manager.EnvironmentVariables(context.Background(), "", "acme-stage")
	_, err := hibernated.apply(plan, false)
	assert.ErrorContains(t, err, "dehibernate")
	assert.Empty(t, exitStatus(err))

	busy := f
	busy.scope.Environment = &cm.Environment{Name: "acme-dev", Status: "updating"}
	_, err = busy.apply(plan, false)
	assert.Equal(t, cm.ExitStatusBusy, exitStatus(err), "a CI job may try again")

	assert.Zero(t, f.fake.count("PATCH /api/program/1/environment/101/variables")+f.fake.count("PATCH "+cmVariablesPath))
}

func TestCloudManagerVariablesAwait(t *testing.T) {
	t.Parallel()
	plan := cm.VariablePlan{Changes: []cm.Variable{{Name: "API_HOST", Value: "api2.example.com", Service: "author"}}}
	variable := func(file string) cmReply { return cmReply{file: "program/1/environment/100/" + file} }

	f := newVariableFixture(t, map[string][]cmReply{
		"PATCH " + cmVariablesPath: noContent(),
		"GET " + cmVariablesPath:   {variable("variables"), variable("variables"), variable("variables-updating"), variable("variables-applied")},
	})
	variables, err := f.apply(plan, true)
	require.NoError(t, err)
	assert.Equal(t, "ready", variables[0].Status)
	assert.Equal(t, "api2.example.com", variables[0].Value, "the old value is no sign of an applied change")

	f = newVariableFixture(t, map[string][]cmReply{
		"PATCH " + cmVariablesPath: noContent(),
		"GET " + cmVariablesPath:   {variable("variables-failed")},
	})
	_, err = f.apply(plan, true)
	assert.Equal(t, cm.ExitStatusFailed, exitStatus(err))
	assert.ErrorContains(t, err, "API_HOST (author)")
}

func TestCloudManagerVariablesPipelineDefaultService(t *testing.T) {
	t.Parallel()
	f := newVariableFixture(t, map[string][]cmReply{"PATCH /api/program/1/pipeline/10/variables": noContent()})
	client, scope, err := f.manager.PipelineVariables(context.Background(), "", "")
	require.NoError(t, err)
	current, err := client.Variables(context.Background(), scope.Links)
	require.NoError(t, err)

	plan, err := scope.PlanSave(current, []cm.Variable{{Name: "MAVEN_OPTS", Value: "-Xmx2g"}}, false)
	require.NoError(t, err)
	assert.Empty(t, plan.Changes, "a variable saved without a service is the one Cloud Manager gave the build step")
	assert.Len(t, scope.PlanDelete(current, []cm.Variable{{Name: "MAVEN_OPTS"}}).Changes, 1)

	plan, err = scope.PlanSave(current, []cm.Variable{{Name: "MAVEN_OPTS", Value: "-Xmx4g"}}, false)
	require.NoError(t, err)
	_, err = f.manager.ApplyVariables(context.Background(), client, scope, plan, false, time.Second)
	require.NoError(t, err)
	assert.Equal(t, []string{`[{"name":"MAVEN_OPTS","value":"-Xmx4g","type":"string","service":"build"}]`}, f.fake.bodiesOf("PATCH /api/program/1/pipeline/10/variables"))
}

func TestCloudManagerFailedEnvironmentEndsWaits(t *testing.T) {
	t.Parallel()
	plan := cm.VariablePlan{Changes: []cm.Variable{{Name: "API_HOST", Value: "api2.example.com", Service: "author"}}}
	f := newVariableFixture(t, map[string][]cmReply{
		"PATCH " + cmVariablesPath:           noContent(),
		"GET " + cmVariablesPath:             {{file: "program/1/environment/100/variables-updating"}},
		"GET /api/program/1/environment/100": {{file: "program/1/environment/100"}, {file: "program/1/environment/100-failed"}},
	})
	_, err := f.apply(plan, true)
	assert.Equal(t, cm.ExitStatusFailed, exitStatus(err), "a failed update leaves the variable pending for good")
	assert.ErrorContains(t, err, "deploy_failed")

	failed := newFakeCloudManager(t, map[string][]cmReply{"GET /api/program/1/environments": {{file: "program/1/environments-failed"}}})
	_, err = failed.aem(t).CloudManager().AwaitEnvironment(context.Background(), "", "acme-dev", time.Minute)
	assert.Equal(t, cm.ExitStatusFailed, exitStatus(err), "a failed environment is not waited for")

	_, scope, err := failed.aem(t).CloudManager().EnvironmentVariables(context.Background(), "", "acme-dev")
	require.NoError(t, err)
	_, err = f.manager.ApplyVariables(context.Background(), f.client, scope, plan, false, time.Second)
	assert.Equal(t, cm.ExitStatusFailed, exitStatus(err), "a failed environment takes no change")
}
