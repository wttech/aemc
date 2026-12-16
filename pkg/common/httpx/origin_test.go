package httpx

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSameOrigin(t *testing.T) {
	t.Parallel()
	assert.True(t, SameOrigin("https://cloudmanager.example/api/tenants", "https://CloudManager.example/api/program/1"))
	assert.False(t, SameOrigin("https://cloudmanager.example/api", "http://cloudmanager.example/api"), "a downgrade to plain HTTP is another origin")
	assert.False(t, SameOrigin("https://cloudmanager.example/api", "https://cloudmanager.example:8443/api"), "another port is another origin")
	assert.False(t, SameOrigin("https://cloudmanager.example/api", "https://elsewhere.example/api"))
	assert.False(t, SameOrigin("/api/program/1", "/api/program/1"), "a relative address has no origin")
}

func TestRedirectWithin(t *testing.T) {
	t.Parallel()
	check := RedirectWithin("https://author-p1-e2.example/adobe/devconsole")
	request := func(address string) *http.Request {
		target, _ := url.Parse(address)
		return &http.Request{URL: target}
	}
	assert.NoError(t, check(request("https://author-p1-e2.example/login"), nil))
	assert.ErrorContains(t, check(request("http://author-p1-e2.example/login"), nil), "refusing to send the credentials")
	assert.ErrorContains(t, check(request("https://elsewhere.example/"), nil), "refusing to send the credentials")
	assert.ErrorContains(t, check(request("https://author-p1-e2.example/x"), make([]*http.Request, 10)), "10 redirects")
}

func TestKeepsCredentials(t *testing.T) {
	t.Parallel()
	target := func(address string) *url.URL {
		parsed, _ := url.Parse(address)
		return parsed
	}
	assert.True(t, KeepsCredentials("http://aem.example:4502", target("http://AEM.example:4502/content.json")))
	assert.True(t, KeepsCredentials("http://aem.example:4502", target("https://aem.example/content.json")), "an upgrade to HTTPS on the same host")
	assert.False(t, KeepsCredentials("https://aem.example", target("http://aem.example/content.json")), "a downgrade to plain HTTP")
	assert.False(t, KeepsCredentials("https://aem.example", target("https://login.example/")), "another host")
	assert.True(t, KeepsCredentials("https://publish-p1-e2.example", target("https://author-p1-e2.example/devconsole"), "author-p1-e2.example"), "a trusted host")
}
