package pkg_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg"
	"github.com/wttech/aemc/pkg/instance"
)

// fakeIMS issues numbered tokens, so a test can tell a renewed token from the first one.
func fakeIMS(t *testing.T) (*httptest.Server, *atomic.Int32) {
	issued := &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := issued.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "token-" + string(rune('0'+n)), "token_type": "bearer", "expires_in": 86399})
	}))
	t.Cleanup(server.Close)
	return server, issued
}

func imsCredentials(server *httptest.Server) instance.IMSCredentials {
	data, _ := json.Marshal(map[string]any{
		"imsEndpoint":      server.URL,
		"scopes":           []string{"openid"},
		"technicalAccount": map[string]string{"clientId": "cid", "clientSecret": "secret"},
	})
	return instance.IMSCredentials{JSON: string(data)}
}

func TestInstanceIMSCredentialsRenewRejectedToken(t *testing.T) {
	t.Parallel()
	ims, issued := fakeIMS(t)
	aem := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token-2" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(aem.Close)

	i := pkg.DefaultAEM().InstanceManager().NewWithCredentials("remote_author", aem.URL, imsCredentials(ims))
	response, err := i.HTTP().Request().Get("/content.json")
	require.NoError(t, err)
	body, _ := io.ReadAll(response.RawBody())
	assert.Equal(t, "ok", string(body))
	assert.Equal(t, int32(2), issued.Load())
}

func TestInstanceIMSCredentialsTokenSharedAcrossInstances(t *testing.T) {
	t.Parallel()
	ims, issued := fakeIMS(t)
	aem := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }))
	t.Cleanup(aem.Close)

	facade := pkg.DefaultAEM()
	for _, id := range []string{"remote_author", "remote_publish"} {
		i := facade.InstanceManager().NewWithCredentials(id, aem.URL, imsCredentials(ims))
		_, err := i.HTTP().Request().Get("/content.json")
		require.NoError(t, err)
	}
	assert.Equal(t, int32(1), issued.Load())
}

func TestInstanceBearerCredentialsRejected(t *testing.T) {
	t.Parallel()
	aem := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	t.Cleanup(aem.Close)

	i := pkg.DefaultAEM().InstanceManager().NewWithCredentials("remote_author", aem.URL, instance.BearerCredentials{Token: "expired"})
	_, err := i.HTTP().Request().Get("/content.json")
	assert.ErrorContains(t, err, "get a new one in the AEM Developer Console")
}

func TestInstanceBasicCredentialsUnchanged(t *testing.T) {
	t.Parallel()
	aem := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, _ := r.BasicAuth()
		_, _ = w.Write([]byte(user + ":" + password))
	}))
	t.Cleanup(aem.Close)

	i := pkg.DefaultAEM().InstanceManager().New("remote_author", aem.URL, "admin", "secret")
	response, err := i.HTTP().Request().Get("/content.json")
	require.NoError(t, err)
	body, _ := io.ReadAll(response.RawBody())
	assert.Equal(t, "admin:secret", string(body))
}
