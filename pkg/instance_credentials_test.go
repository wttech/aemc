package pkg

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg/instance"
)

// Every existing project reads its instance credentials through credentialsFromConfig, the legacy 'user' and
// 'password' included; their environment variables must keep overriding them.
func TestCredentialsFromConfig(t *testing.T) {
	fromURL := instance.BasicCredentials{User: "admin", Password: "admin"}
	// the values as in a project's config file, below the environment variables
	read := func(file string) (instance.Credentials, error) {
		aem := DefaultAEM()
		values := aem.Config().Values()
		values.SetConfigType("yaml")
		require.NoError(t, values.MergeConfig(strings.NewReader("instance:\n  config:\n    remote_author:\n"+file)))
		return aem.InstanceManager().credentialsFromConfig("remote_author", fromURL)
	}
	const legacy = "      user: deployer\n      password: secret\n"
	const block = "      credentials:\n        type: basic\n        user: deployer\n        password: secret\n"

	credentials, err := read("      http_url: http://127.0.0.1:4502\n")
	require.NoError(t, err)
	assert.Equal(t, fromURL, credentials, "the URL's credentials without any in the config")

	credentials, err = read(legacy)
	require.NoError(t, err)
	assert.Equal(t, instance.BasicCredentials{User: "deployer", Password: "secret"}, credentials, "legacy 'user' and 'password'")

	t.Setenv("AEM_INSTANCE_CONFIG_REMOTE_AUTHOR_PASSWORD", "from-env")
	credentials, err = read(legacy)
	require.NoError(t, err)
	assert.Equal(t, instance.BasicCredentials{User: "deployer", Password: "from-env"}, credentials, "legacy password from its variable")

	_, err = read(block)
	assert.ErrorContains(t, err, "AEM_INSTANCE_CONFIG_REMOTE_AUTHOR_CREDENTIALS_PASSWORD", "the legacy variable next to 'credentials' says which one to use")

	t.Setenv("AEM_INSTANCE_CONFIG_REMOTE_AUTHOR_PASSWORD", "")
	t.Setenv("AEM_INSTANCE_CONFIG_REMOTE_AUTHOR_CREDENTIALS_PASSWORD", "from-env")
	credentials, err = read(block)
	require.NoError(t, err)
	assert.Equal(t, instance.BasicCredentials{User: "deployer", Password: "from-env"}, credentials, "credentials password from its variable")
}
