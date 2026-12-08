package instance

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseCloudHost(t *testing.T) {
	t.Parallel()

	host, ok := ParseCloudHost("author-p116014-e2270048.adobeaemcloud.com")
	assert.True(t, ok)
	assert.Equal(t, CloudHost{Service: CloudServiceAuthor, ProgramID: "116014", EnvironmentID: "2270048"}, host)
	assert.Equal(t, RoleAuthor, host.Role())

	host, ok = ParseCloudHost("preview-p1-e2-cmstg.adobeaemcloud.com")
	assert.True(t, ok)
	assert.Equal(t, CloudServicePreview, host.Service)
	assert.Equal(t, RolePublish, host.Role())
	assert.Equal(t, "p1-e2", host.Environment())
	assert.Equal(t, "https://author-p1-e2-cmstg.adobeaemcloud.com", host.AuthorURL())

	_, ok = ParseCloudHost("www.example.com")
	assert.False(t, ok)
	_, ok = ParseCloudHost("author-p1-e2.adobeaemcloud.com.example.com")
	assert.False(t, ok)
	_, ok = ParseCloudHost("127.0.0.1")
	assert.False(t, ok)
}
