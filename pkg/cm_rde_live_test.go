//go:build cm_test

package pkg_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg/devconsole"
	"github.com/wttech/aemc/pkg/rde"
)

// TestCloudManagerLiveRDE installs an OSGi configuration on an RDE, reads it back and deletes it, leaving the RDE as it was.
// It changes the RDE, so it runs only with AEM_CM_TEST_RDE naming one that may be changed; the credential needs the profile AEM Users of the RDE's author.
func TestCloudManagerLiveRDE(t *testing.T) {
	name := os.Getenv("AEM_CM_TEST_RDE")
	if name == "" {
		t.Skip("set AEM_CM_TEST_RDE to an RDE that may be changed")
	}
	manager := liveCloudManager(t)
	ctx := context.Background()
	_, _, env, err := manager.FindRDE(ctx, "", name)
	require.NoError(t, err)

	const pid = "com.adobe.aemc.test.LiveRDE"
	file := filepath.Join(t.TempDir(), pid+".cfg.json")
	require.NoError(t, os.WriteFile(file, []byte(`{"enabled":true}`), 0o644))
	source, err := rde.Prepare(file, "", "", nil)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = env.Delete(context.Background(), pid, rde.DeleteOptions{Timeout: 10 * time.Minute}) })

	update, err := env.Install(ctx, *source, rde.InstallOptions{Service: "author", Timeout: 10 * time.Minute})
	require.NoError(t, err)
	assert.Equal(t, devconsole.UpdateCompleted, update.Status)

	status, err := env.Status(ctx)
	require.NoError(t, err)
	assert.True(t, lo.ContainsBy(status.Items, func(a devconsole.Artifact) bool { return a.Matches(pid) && a.Service == "author" }), "installed on author")

	deleted, err := env.Delete(ctx, pid, rde.DeleteOptions{Timeout: 10 * time.Minute})
	require.NoError(t, err)
	assert.Len(t, deleted, 1)
}
