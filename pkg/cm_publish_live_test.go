//go:build cm_test

package pkg_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg/cm"
	"github.com/wttech/aemc/pkg/common/gitx"
)

// TestMain answers git's credential prompts when git starts this test binary as its askpass program,
// as it starts the aem binary in real use.
func TestMain(m *testing.M) {
	if answer, ok := gitx.AskpassAnswer(os.Args, os.Getenv); ok {
		fmt.Println(answer)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// TestCloudManagerLivePublish pushes to a temporary branch of the repository the default pipeline builds, and deletes it at the end.
// It runs only with AEM_CM_PUBLISH_BRANCH set to a branch no pipeline builds, so no build starts; git credentials come from
// AEM_CM_GIT_USERNAME and AEM_CM_GIT_PASSWORD or git's credential helpers.
func TestCloudManagerLivePublish(t *testing.T) {
	branch := os.Getenv("AEM_CM_PUBLISH_BRANCH")
	if branch == "" {
		t.Skip("set AEM_CM_PUBLISH_BRANCH to a temporary branch no pipeline builds")
	}
	manager := liveCloudManager(t)
	ctx := context.Background()

	client, program, err := manager.FindProgram(ctx, "")
	require.NoError(t, err)
	pipelines, err := client.Pipelines(ctx, *program)
	require.NoError(t, err)
	for _, pipeline := range pipelines {
		require.NotEqual(t, branch, pipeline.Ref(), "pipeline '%s' builds the branch, so publishing would start it", pipeline.Name)
	}
	repository, target, err := manager.PublishTarget(ctx, "", branch)
	require.NoError(t, err)
	require.Equal(t, branch, target)
	t.Cleanup(func() { deleteBranch(t, repository.RepositoryURL, branch) })

	dir := t.TempDir()
	write := func(name, content string) {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	}
	write("pom.xml", "<project/>")
	write("core/README.md", "published by the AEM Compose live test")

	first, err := manager.Publish(ctx, *repository, branch, dir, false)
	require.NoError(t, err)
	assert.True(t, first.Changed)
	assert.Empty(t, first.Previous, "the branch is new")

	again, err := manager.Publish(ctx, *repository, branch, dir, false)
	require.NoError(t, err)
	assert.False(t, again.Changed, "the branch already holds the snapshot")
	assert.Equal(t, first.Commit, again.Commit)

	write("core/README.md", "changed")
	second, err := manager.Publish(ctx, *repository, branch, dir, false)
	require.NoError(t, err)
	assert.True(t, second.Changed)
	assert.Equal(t, first.Commit, second.Previous, "appended on top")

	single, err := manager.Publish(ctx, *repository, branch, dir, true)
	require.NoError(t, err)
	assert.True(t, single.Changed)
	assert.Equal(t, second.Commit, single.Previous)
	assert.Equal(t, cm.PublishSingleCommit, single.Mode)
}

// deleteBranch removes the temporary branch, also after a failure; how to do it by hand is logged when it cannot.
func deleteBranch(t *testing.T, url, branch string) {
	askpass, _ := os.Executable()
	git := gitx.Git{}.Remote(gitx.Credentials{Username: os.Getenv("AEM_CM_GIT_USERNAME"), Password: os.Getenv("AEM_CM_GIT_PASSWORD")}, askpass, false)
	tip, err := git.RemoteTip(context.Background(), url, branch)
	if err == nil && tip == "" {
		return
	}
	if _, err = git.Run(context.Background(), "push", "--quiet", "--", url, ":"+gitx.BranchRef(branch)); err != nil {
		t.Errorf("cannot delete branch '%s' of '%s': %s; delete it with 'git push %s :%s'", branch, url, err, url, branch)
	}
}
