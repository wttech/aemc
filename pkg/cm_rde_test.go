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

const rdeAPI = "/adobe/experimental/devconsole-expires-20261015/devconsole"

func TestCloudManagerFindRDE(t *testing.T) {
	t.Parallel()
	fake := newFakeCloudManager(t, map[string][]cmReply{
		"GET " + rdeAPI + "/rde-updates/artifacts": {{status: http.StatusOK, body: `{"status":"Ready","items":[]}`}},
	})
	manager := fake.aem(t).CloudManager()

	_, environment, env, err := manager.FindRDE(context.Background(), "", "acme-rde")
	require.NoError(t, err)
	assert.Equal(t, "acme-rde", environment.Name)
	artifacts, err := env.Status(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "Ready", artifacts.Status)
	request := fake.lastRequest()
	assert.Equal(t, "Bearer "+cmToken(t), request.Header.Get("Authorization"), "the Cloud Manager credentials reach the RDE's AEM Developer Console API")

	_, _, _, err = manager.FindRDE(context.Background(), "", "acme-dev")
	assert.ErrorContains(t, err, "not a Rapid Development Environment")
}

// Right after the reset is accepted, the RDE may still read ready (Adobe behavior cm-rde-reset-lag);
// its address is built, as it has no link (Adobe behavior cm-rde-reset-address).
func TestCloudManagerResetRDE(t *testing.T) {
	t.Parallel()
	environment := "GET /api/program/1/environment/102"
	fake := newFakeCloudManager(t, map[string][]cmReply{
		environment: {
			{file: "program/1/environment/102-ready"},     // before: ready to take it
			{file: "program/1/environment/102-ready"},     // after: not reset yet
			{file: "program/1/environment/102-resetting"}, // resetting
			{file: "program/1/environment/102-ready"},     // done
		},
		"PUT /api/program/1/environment/102/reset": {{status: http.StatusOK}},
	})
	aem := fake.aem(t)
	aem.Config().Values().Set("cm.rde.interval", time.Millisecond)
	manager := aem.CloudManager()
	client, rdeEnvironment, _, err := manager.FindRDE(context.Background(), "", "acme-rde")
	require.NoError(t, err)

	reset, err := manager.ResetRDE(context.Background(), client, *rdeEnvironment, time.Minute)
	require.NoError(t, err)
	assert.Equal(t, "ready", reset.Status)
	assert.Equal(t, 1, fake.count("PUT /api/program/1/environment/102/reset"))
	assert.Equal(t, 4, fake.count(environment), "ready only after it was seen resetting")

	failed := newFakeCloudManager(t, map[string][]cmReply{
		environment: {{file: "program/1/environment/102-ready"}, {file: "program/1/environment/102-resetting"}, {status: http.StatusOK, body: `{"id":"102","name":"acme-rde","type":"rde","status":"reset_failed"}`}},
		"PUT /api/program/1/environment/102/reset": {{status: http.StatusOK}},
	})
	failedAEM := failed.aem(t)
	failedAEM.Config().Values().Set("cm.rde.interval", time.Millisecond)
	manager = failedAEM.CloudManager()
	client, rdeEnvironment, _, err = manager.FindRDE(context.Background(), "", "acme-rde")
	require.NoError(t, err)
	_, err = manager.ResetRDE(context.Background(), client, *rdeEnvironment, time.Minute)
	var failedErr *cm.EnvironmentFailedError
	require.ErrorAs(t, err, &failedErr)
	assert.Equal(t, cm.ExitStatusFailed, failedErr.ExitStatus())
}
