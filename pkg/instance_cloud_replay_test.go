package pkg_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg"
	"github.com/wttech/aemc/pkg/instance"
)

const (
	replayAuthorURL = "https://author-p1-e2.adobeaemcloud.com"
	// hibernationPage is the page Adobe serves on every path of a hibernated environment (shortened, same markers).
	hibernationPage = `<!DOCTYPE html><html><head><title>AEM Cloud Service</title></head><body><h1>This environment is hibernated.</h1></body></html>`
)

// fakeAdobeHost serves every Adobe-managed host from handler: the default transport, which instance transports clone,
// dials the fake server whatever host is asked. It changes a global, so its tests do not run in parallel.
func fakeAdobeHost(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	original := http.DefaultTransport
	transport := original.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	http.DefaultTransport = transport
	t.Cleanup(func() { http.DefaultTransport = original })
}

// replayAuthor is a cloud author on an Adobe-managed host; basic credentials let the fake's certificate pass.
func replayAuthor(t *testing.T) *pkg.Instance {
	t.Helper()
	aem := pkg.DefaultAEM()
	aem.Config().Values().Set("instance.http.ignore_ssl_errors", true)
	return aem.InstanceManager().NewWithCredentials("cloud_author", replayAuthorURL, instance.BasicCredentials{User: "admin", Password: "admin"})
}

// releaseStatus answers the AEM Developer Console status of a release whose author tier is in the given state.
func releaseStatus(w http.ResponseWriter, release, author string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"namespace":"ns","status":{"releaseState":"` + release + `","tiers":{"author":{"enabled":true,"desired":1,"available":1,"state":"` + author + `"}}}}`))
}

func TestCloudAuthorHibernationPage(t *testing.T) {
	devconsole := pkg.DefaultAEM().Config().Values().GetString("instance.cloud.devconsole.path")
	for _, c := range []struct {
		name, release, author string
		hibernated            bool
	}{
		{"confirmed by the release state", "hibernated", "stopped", true},
		{"page carrying the marker while the author runs", "running", "running", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			fakeAdobeHost(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.HasPrefix(r.URL.Path, devconsole) {
					releaseStatus(w, c.release, c.author)
					return
				}
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = w.Write([]byte(hibernationPage))
			})
			response, err := replayAuthor(t).HTTP().Request().Get("/content.json")
			var hibernated *pkg.HibernatedError
			if !c.hibernated {
				require.NoError(t, err)
				defer func() { _ = response.RawBody().Close() }()
				assert.Equal(t, http.StatusOK, response.StatusCode(), "a page the release state does not confirm is passed on intact")
				return
			}
			require.ErrorAs(t, err, &hibernated, "a 200 answer is the hibernation page, not content")
			assert.Equal(t, "p1-e2", hibernated.Environment)
			assert.Contains(t, err.Error(), "aem instance dehibernate")
		})
	}
}

func TestCloudAuthorOSGiConsoleRefused(t *testing.T) {
	requests := 0
	fakeAdobeHost(t, func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.WriteHeader(http.StatusForbidden)
	})
	_, err := replayAuthor(t).HTTP().Request().Get(pkg.ConsolePath + "/bundles.json")
	assert.ErrorContains(t, err, "not available on AEM as a Cloud Service")
	assert.Zero(t, requests, "the request is not sent")
}
