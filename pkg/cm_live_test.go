//go:build cm_test

package pkg_test

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg"
	"github.com/wttech/aemc/pkg/cfg"
	"github.com/wttech/aemc/pkg/cm"
)

// liveCloudManager reaches the real Cloud Manager with an OAuth Server-to-Server credential, as configured by
// AEM_CM_CLIENT_ID, AEM_CM_CLIENT_SECRET, AEM_CM_ORG_ID, AEM_CM_PROGRAM_DEFAULT and AEM_CM_PIPELINE_DEFAULT.
// The tests only read: no pipeline is started.
func liveCloudManager(t *testing.T) *pkg.CloudManager {
	t.Helper()
	credentials := map[string]any{"type": "oauth"}
	for key, name := range map[string]string{"client_id": "AEM_CM_CLIENT_ID", "client_secret": "AEM_CM_CLIENT_SECRET", "org_id": "AEM_CM_ORG_ID"} {
		value := os.Getenv(name)
		if value == "" {
			t.Fatalf("set %s", name)
		}
		credentials[key] = value
	}
	for _, name := range []string{"AEM_CM_PROGRAM_DEFAULT", "AEM_CM_PIPELINE_DEFAULT"} {
		if os.Getenv(name) == "" {
			t.Fatalf("set %s", name)
		}
	}
	config := cfg.NewConfig()
	config.Values().Set("cm.credentials", credentials)
	return pkg.NewAEM(config).CloudManager()
}

func TestCloudManagerLiveRead(t *testing.T) {
	t.Parallel()
	manager := liveCloudManager(t)
	ctx := context.Background()

	programs, err := manager.Programs(context.Background())
	require.NoError(t, err)
	assert.NotEmpty(t, programs)

	client, program, err := manager.FindProgram(context.Background(), "")
	require.NoError(t, err)
	environments, err := client.Environments(ctx, *program)
	require.NoError(t, err)
	assert.NotEmpty(t, environments)

	_, _, pipeline, err := manager.FindPipeline(context.Background(), "", "")
	require.NoError(t, err)
	executions, err := client.Executions(ctx, *pipeline)
	require.NoError(t, err)
	for _, execution := range executions {
		assert.NotEmpty(t, execution.Status, execution.ID)
	}
	current, err := client.CurrentExecution(ctx, *pipeline)
	require.NoError(t, err)
	if current != nil {
		read, err := client.Execution(ctx, *pipeline, current.ID)
		require.NoError(t, err)
		assert.NotEmpty(t, read.Steps())
	}
}

func TestCloudManagerLiveLogs(t *testing.T) {
	t.Parallel()
	manager := liveCloudManager(t)
	ctx := context.Background()
	client, program, err := manager.FindProgram(ctx, "")
	require.NoError(t, err)
	environments, err := client.Environments(ctx, *program)
	require.NoError(t, err)
	require.NotEmpty(t, environments)

	logs, err := manager.EnvironmentLogs(ctx, "", environments[0].ID)
	require.NoError(t, err)
	require.NotEmpty(t, logs.Environment.LogOptions)
	files, err := logs.List(ctx, cm.LogQuery{Days: cm.LogDaysMax})
	require.NoError(t, err)
	if len(files) == 0 {
		t.Skipf("environment '%s' has no logs of the last days", logs.Environment.Name)
	}
	// the oldest day is read from its compressed copy, the newest from its live file
	option := files[0].Option()
	var out bytes.Buffer
	downloaded, err := logs.Download(ctx, option, cm.DownloadOptions{Date: cm.LogsOf(files, option)[0].Date}, &out)
	require.NoError(t, err)
	assert.Len(t, downloaded, 1)
	assert.NotZero(t, out.Len())
}
