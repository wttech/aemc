//go:build cloud_test

package pkg_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg"
	"github.com/wttech/aemc/pkg/instance"
)

// cloudAuthor connects to an AEM as a Cloud Service author with an AEM technical account, as configured by
// AEM_CLOUD_AUTHOR_HTTP_URL and AEM_CLOUD_CREDENTIALS_FILE (the JSON from the AEM Developer Console).
// The technical account needs a group in AEM that may write '/var' and manage packages.
func cloudAuthor(t *testing.T) *pkg.Instance {
	t.Helper()
	url := os.Getenv("AEM_CLOUD_AUTHOR_HTTP_URL")
	file := os.Getenv("AEM_CLOUD_CREDENTIALS_FILE")
	if url == "" || file == "" {
		t.Fatal("set AEM_CLOUD_AUTHOR_HTTP_URL and AEM_CLOUD_CREDENTIALS_FILE")
	}
	aem := pkg.DefaultAEM()
	return aem.InstanceManager().NewWithCredentials("cloud_author", url, instance.IMSCredentials{File: file})
}

func TestCloudAuthorIsRecognized(t *testing.T) {
	t.Parallel()
	author := cloudAuthor(t)

	assert.True(t, author.IsCloud())
	assert.True(t, author.IsAuthor())

	results, err := author.Manager().CheckOne(*author, []pkg.Checker{author.Manager().CheckOpts.Reachable, author.Manager().CheckOpts.CloudHealth})
	require.NoError(t, err)
	for _, result := range results {
		assert.True(t, result.Ok(), result.Text())
	}

	_, err = author.OSGI().BundleManager().List()
	assert.ErrorContains(t, err, "not available on AEM as a Cloud Service")
}

func TestCloudAuthorRepoRoundTrip(t *testing.T) {
	t.Parallel()
	author := cloudAuthor(t)
	path := "/var/aemc_cloud_test_repo"
	t.Cleanup(func() { _ = author.Repo().Delete(path) })

	require.NoError(t, author.Repo().Save(path, map[string]any{"message": "hello"}))
	props, err := author.Repo().Read(path)
	require.NoError(t, err)
	assert.Equal(t, "hello", props["message"])
}

func TestCloudAuthorPackageRoundTrip(t *testing.T) {
	t.Parallel()
	author := cloudAuthor(t)
	contentPath := "/var/aemc_cloud_test_package"
	t.Cleanup(func() { _ = author.Repo().Delete(contentPath) })
	require.NoError(t, author.Repo().Save(contentPath, map[string]any{"message": "packaged"}))

	packageManager := author.PackageManager()
	remotePath, err := packageManager.Create(pkg.PackageCreateOpts{
		PID:         "aemc:cloud-test:1.0.0",
		FilterRoots: []string{contentPath},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = packageManager.Delete(remotePath) })

	require.NoError(t, packageManager.Build(remotePath))
	require.NoError(t, packageManager.Install(remotePath))
	found, err := packageManager.Find("aemc:cloud-test:1.0.0")
	require.NoError(t, err)
	assert.NotNil(t, found)
}
