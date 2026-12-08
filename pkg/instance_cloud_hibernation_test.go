//go:build cloud_test && cloud_slow_test

package pkg_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg"
	"github.com/wttech/aemc/pkg/instance"
)

// TestCloudHibernationCycle hibernates and wakes the whole environment of AEM_CLOUD_AUTHOR_HTTP_URL (about 20 minutes).
// Run it only against a sandbox environment nobody else uses at the time; it leaves the environment running.
func TestCloudHibernationCycle(t *testing.T) {
	author := cloudAuthor(t)
	environment, err := author.CloudEnvironment()
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = environment.Dehibernate()
		assert.NoError(t, environment.AwaitRunning(pkg.ReleaseUntilAll))
	})

	// a scenario that finds its environment hibernated wakes it first
	_, err = environment.Dehibernate()
	require.NoError(t, err)
	require.NoError(t, environment.AwaitRunning(pkg.ReleaseUntilAll))

	changed, err := environment.Hibernate()
	require.NoError(t, err)
	assert.True(t, changed)
	require.NoError(t, environment.AwaitHibernated())
	assert.Contains(t, author.State().Attributes, "hibernated")

	_, err = author.Repo().Read("/content")
	var hibernated *pkg.HibernatedError
	require.ErrorAs(t, err, &hibernated)
	assert.Contains(t, hibernated.Error(), "aem instance dehibernate")

	// with waking on demand, the same request wakes the environment and succeeds
	aem := pkg.DefaultAEM()
	aem.Config().Values().Set("instance.cloud.dehibernate.auto", true)
	waking := aem.InstanceManager().NewWithCredentials("cloud_author", os.Getenv("AEM_CLOUD_AUTHOR_HTTP_URL"), instance.IMSCredentials{File: os.Getenv("AEM_CLOUD_CREDENTIALS_FILE")})
	props, err := waking.Repo().Read("/content")
	require.NoError(t, err)
	assert.NotEmpty(t, props)
	assert.Contains(t, waking.State().Attributes, "running")
}
