package cdn_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg/cdn"
)

// fakeCDN answers purges as the CDN of AEM as a Cloud Service does, given a key, and records what it received.
type fakeCDN struct {
	server   *httptest.Server
	key      string
	statuses []int // answered in turn before the purge is done, e.g. 503
	mu       sync.Mutex
	received []http.Header
	paths    []string
}

func newFakeCDN(t *testing.T, key string, statuses ...int) *fakeCDN {
	f := &fakeCDN{key: key, statuses: statuses}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.received = append(f.received, r.Header.Clone())
		f.paths = append(f.paths, r.Method+" "+r.URL.Path)
		switch {
		case len(f.statuses) > 0:
			status := f.statuses[0]
			f.statuses = f.statuses[1:]
			w.WriteHeader(status)
		case r.Header.Get("X-AEM-Purge-Key") != f.key:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("invalid purge key"))
		default:
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		}
	}))
	t.Cleanup(f.server.Close)
	return f
}

func purger() *cdn.Purger {
	return cdn.New(cdn.Options{Timeout: time.Second, Retries: 2, RetryWait: time.Millisecond, RetryMaxWait: time.Millisecond})
}

func TestPurgePathsAndSurrogateKeys(t *testing.T) {
	t.Parallel()
	f := newFakeCDN(t, "k3y")
	purged, err := purger().Purge(context.Background(), f.server.URL+"/", "k3y", cdn.Target{
		Paths: []string{"/content/site/en.html", "/content/site/de.html"}, SurrogateKeys: []string{"product-1", "product-2"}, Soft: true,
	})
	require.NoError(t, err)
	assert.Len(t, purged, 3)
	assert.Equal(t, []string{"PURGE /content/site/en.html", "PURGE /content/site/de.html", "PURGE /"}, f.paths, "one request per path, one for the keys")
	for _, header := range f.received {
		assert.Equal(t, "k3y", header.Get("X-AEM-Purge-Key"))
		assert.Equal(t, "soft", header.Get("X-AEM-Purge"))
	}
	assert.Equal(t, "product-1 product-2", f.received[2].Get("Surrogate-Key"), "keys are separated by spaces")
	assert.Empty(t, f.received[0].Get("Surrogate-Key"))
}

func TestPurgeHardAndAll(t *testing.T) {
	t.Parallel()
	f := newFakeCDN(t, "k3y")
	_, err := purger().Purge(context.Background(), f.server.URL, "k3y", cdn.Target{Paths: []string{"/a"}})
	require.NoError(t, err)
	_, err = purger().Purge(context.Background(), f.server.URL, "k3y", cdn.Target{All: true})
	require.NoError(t, err)
	assert.Empty(t, f.received[0].Get("X-AEM-Purge"), "a hard purge is the default and sends no mode")
	assert.Equal(t, "all", f.received[1].Get("X-AEM-Purge"))
	assert.Equal(t, "PURGE /", f.paths[1])
}

func TestPurgeRefusedKey(t *testing.T) {
	t.Parallel()
	f := newFakeCDN(t, "k3y")
	purged, err := purger().Purge(context.Background(), f.server.URL, "wrong", cdn.Target{Paths: []string{"/a", "/b"}})
	var refused *cdn.RefusedError
	require.ErrorAs(t, err, &refused)
	assert.Contains(t, err.Error(), "cdn.yaml")
	assert.Empty(t, purged)
	assert.Len(t, f.paths, 1, "the first refusal stops, and is not retried")
}

func TestPurgeRetriesTransientFailures(t *testing.T) {
	t.Parallel()
	f := newFakeCDN(t, "k3y", http.StatusServiceUnavailable, http.StatusTooManyRequests)
	_, err := purger().Purge(context.Background(), f.server.URL, "k3y", cdn.Target{Paths: []string{"/a"}})
	require.NoError(t, err)
	assert.Len(t, f.paths, 3)
}

func TestPurgeNoRedirect(t *testing.T) {
	t.Parallel()
	elsewhere := newFakeCDN(t, "k3y")
	redirecting := httptest.NewServer(http.RedirectHandler(elsewhere.server.URL, http.StatusFound))
	t.Cleanup(redirecting.Close)
	_, err := purger().Purge(context.Background(), redirecting.URL, "k3y", cdn.Target{Paths: []string{"/a"}})
	assert.Error(t, err)
	assert.Empty(t, elsewhere.paths, "the key goes nowhere but to the named domain")
}

func TestTargetValidate(t *testing.T) {
	t.Parallel()
	assert.ErrorContains(t, cdn.Target{}.Validate(), "name what to purge")
	assert.ErrorContains(t, cdn.Target{All: true, Paths: []string{"/a"}}.Validate(), "no room")
	assert.ErrorContains(t, cdn.Target{All: true, Soft: true}.Validate(), "always hard")
	assert.ErrorContains(t, cdn.Target{Paths: []string{"a"}}.Validate(), "must begin with '/'")
	assert.NoError(t, cdn.Target{SurrogateKeys: []string{"k"}}.Validate())
}
