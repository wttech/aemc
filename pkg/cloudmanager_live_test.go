//go:build cm_test

package pkg_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg"
	"github.com/wttech/aemc/pkg/cfg"
)

// liveCloudManager reaches the real Cloud Manager with an OAuth Server-to-Server credential, as configured by
// AEM_CLOUDMANAGER_CLIENT_ID, AEM_CLOUDMANAGER_CLIENT_SECRET, AEM_CLOUDMANAGER_ORG_ID, AEM_CLOUDMANAGER_PROGRAM and AEM_CLOUDMANAGER_PIPELINE.
// The tests only read: no pipeline is started.
func liveCloudManager(t *testing.T) *pkg.CloudManager {
	t.Helper()
	credentials := map[string]any{"type": "oauth"}
	for key, name := range map[string]string{"client_id": "AEM_CLOUDMANAGER_CLIENT_ID", "client_secret": "AEM_CLOUDMANAGER_CLIENT_SECRET", "org_id": "AEM_CLOUDMANAGER_ORG_ID"} {
		value := os.Getenv(name)
		if value == "" {
			t.Fatalf("set %s", name)
		}
		credentials[key] = value
	}
	for _, name := range []string{"AEM_CLOUDMANAGER_PROGRAM", "AEM_CLOUDMANAGER_PIPELINE"} {
		if os.Getenv(name) == "" {
			t.Fatalf("set %s", name)
		}
	}
	config := cfg.NewConfig()
	config.Values().Set("cloudmanager.credentials", credentials)
	return pkg.NewAEM(config).CloudManager()
}

func TestCloudManagerLiveRead(t *testing.T) {
	t.Parallel()
	cm := liveCloudManager(t)
	ctx := context.Background()

	programs, err := cm.Programs(context.Background())
	require.NoError(t, err)
	assert.NotEmpty(t, programs)

	client, program, err := cm.FindProgram(context.Background(), "")
	require.NoError(t, err)
	environments, err := client.Environments(ctx, *program)
	require.NoError(t, err)
	assert.NotEmpty(t, environments)

	_, _, pipeline, err := cm.FindPipeline(context.Background(), "", "")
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
