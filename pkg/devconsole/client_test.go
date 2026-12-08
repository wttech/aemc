package devconsole

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTierPhase(t *testing.T) {
	t.Parallel()
	tests := map[string]Tier{
		TierHibernated: {Enabled: false, Available: 1, State: "running"},
		TierStarting:   {Enabled: true, State: "starting"},
		TierDegraded:   {Enabled: true, Available: 0, State: "running"},
		TierRunning:    {Enabled: true, Desired: 1, Available: 1, State: "running"},
	}
	for expected, tier := range tests {
		assert.Equal(t, expected, tier.Phase(), "%+v", tier)
	}
	assert.Equal(t, TierHibernated, Tier{Enabled: true, State: "stopped"}.Phase())
	assert.Equal(t, TierDegraded, Tier{Enabled: true, Available: 1, State: "updating"}.Phase())
}

// The payloads are those recorded from the AEM Developer Console API (see the project's notes).
func fakeAPI(t *testing.T) *httptest.Server {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/releases/status":
			_, _ = w.Write([]byte(`{"namespace":"ns","status":{"releaseState":"starting","releaseType":"dev","replicas":2,"available":1,"lastUpdate":"2026-12-08T08:30:57.000Z","tiers":{"author":{"enabled":true,"desired":2,"available":2,"state":"running"},"publish":{"enabled":true,"desired":1,"available":0,"state":"starting"},"preview":{"enabled":false,"desired":0,"available":0,"state":"stopped"}}}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/releases/dehibernate" && r.Header.Get("Content-Type") == "application/json":
			_, _ = w.Write([]byte(`{"ok":true,"message":"hibernation-cm-p1-e2 process started","statusCode":201}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/releases/hibernate":
			_, _ = w.Write([]byte(`{"ok":false,"message":"not a sandbox program"}`))
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestClientStatus(t *testing.T) {
	t.Parallel()
	client := &Client{BaseURL: fakeAPI(t).URL + "/api", HTTP: http.DefaultClient}

	release, err := client.Status(context.Background())
	require.NoError(t, err)
	assert.Equal(t, ReleaseStarting, release.State)
	assert.False(t, release.Hibernated())
	assert.True(t, release.TierRunning("author"))
	assert.False(t, release.TierRunning("publish"))
	assert.False(t, release.TierRunning("preview"))
	assert.False(t, release.TierRunning("unknown"))
}

func TestReleaseHibernating(t *testing.T) {
	t.Parallel()
	stopped := Tier{Enabled: true, State: "stopped"}
	running := Tier{Enabled: true, Desired: 1, Available: 1, State: "running"}

	assert.True(t, Release{State: ReleaseRunning, Tiers: map[string]Tier{"author": stopped, "publish": running}}.Hibernating())
	assert.False(t, Release{State: ReleaseRunning, Tiers: map[string]Tier{"author": running, "publish": stopped}}.Hibernating())
	assert.False(t, Release{State: ReleaseHibernated, Tiers: map[string]Tier{"author": stopped}}.Hibernating())
}

func TestClientActions(t *testing.T) {
	t.Parallel()
	client := &Client{BaseURL: fakeAPI(t).URL + "/api", HTTP: http.DefaultClient}

	assert.NoError(t, client.Dehibernate(context.Background()))
	assert.ErrorContains(t, client.Hibernate(context.Background()), "not a sandbox program")

	denied := &Client{BaseURL: fakeAPI(t).URL + "/other", HTTP: http.DefaultClient}
	_, err := denied.Status(context.Background())
	assert.ErrorContains(t, err, "403 Forbidden")
	assert.ErrorContains(t, err, "AEM Developer Console")
}
