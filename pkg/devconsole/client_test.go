package devconsole

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// states are the defaults of 'instance.cloud.release.*'.
var states = States{
	ReleaseRunning: []string{"running"}, ReleaseHibernated: []string{"hibernated"},
	TierRunning: []string{"running"}, TierStarting: []string{"starting"}, TierStopped: []string{"stopped"}, TierUpdating: []string{"updating"},
}

func tier(enabled bool, desired, available int, state string) Tier {
	return Tier{Enabled: enabled, Desired: desired, Available: available, State: state, states: states}
}

func TestTierPhase(t *testing.T) {
	t.Parallel()
	tests := map[string]Tier{
		TierHibernated: tier(false, 0, 1, "running"),
		TierStarting:   tier(true, 0, 0, "starting"),
		TierDegraded:   tier(true, 0, 0, "running"),
		TierRunning:    tier(true, 1, 1, "running"),
		TierUnknown:    tier(true, 1, 1, "idle"),
	}
	for expected, tier := range tests {
		assert.Equal(t, expected, tier.Phase(), "%+v", tier)
	}
	assert.Equal(t, TierHibernated, tier(true, 0, 0, "stopped").Phase())
	assert.Equal(t, TierDegraded, tier(true, 0, 1, "updating").Phase())
	assert.False(t, tier(true, 1, 1, "idle").Running(), "a state Adobe adds is never taken as running")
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
	client := &Client{BaseURL: fakeAPI(t).URL + "/api", HTTP: http.DefaultClient, States: states}

	release, err := client.Status(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "starting", release.State)
	assert.False(t, release.Running())
	assert.Empty(t, release.UnknownTierStates())
	assert.False(t, release.Hibernated())
	assert.True(t, release.TierRunning("author"))
	assert.False(t, release.TierRunning("publish"))
	assert.False(t, release.TierRunning("preview"))
	assert.False(t, release.TierRunning("unknown"))
}

func TestReleaseHibernating(t *testing.T) {
	t.Parallel()
	stopped := tier(true, 0, 0, "stopped")
	running := tier(true, 1, 1, "running")
	release := func(state string, tiers map[string]Tier) Release {
		return Release{State: state, Tiers: tiers, states: states}
	}

	assert.True(t, release("running", map[string]Tier{"author": stopped, "publish": running}).Hibernating())
	assert.False(t, release("running", map[string]Tier{"author": running, "publish": stopped}).Hibernating())
	assert.False(t, release("hibernated", map[string]Tier{"author": stopped}).Hibernating())
	assert.Equal(t, []string{"publish: idle"}, release("running", map[string]Tier{"author": running, "publish": tier(true, 1, 1, "idle")}).UnknownTierStates())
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

// Adobe behavior devconsole-action-in-progress: repeating an action while its job runs is refused with the job's
// Kubernetes conflict inside the message, while the release state does not show it yet.
func TestClientActionInProgress(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":false,"message":"Failed, unable to launch job: statusMessage: HTTP-Code: 409\nMessage: Unknown API Status Code! | Body: \"{\\\"kind\\\":\\\"Status\\\",\\\"status\\\":\\\"Failure\\\",\\\"message\\\":\\\"jobs.batch \\\\\\\"hibernation-cm-p1-e2\\\\\\\" already exists\\\",\\\"reason\\\":\\\"AlreadyExists\\\",\\\"code\\\":409}\""}`))
	}))
	t.Cleanup(server.Close)
	client := &Client{BaseURL: server.URL, HTTP: http.DefaultClient, InProgressReasons: []string{"AlreadyExists"}}

	err := client.Hibernate(context.Background())
	assert.ErrorIs(t, err, ErrInProgress)
	assert.ErrorIs(t, client.Dehibernate(context.Background()), ErrInProgress)

	unaware := &Client{BaseURL: server.URL, HTTP: http.DefaultClient}
	err = unaware.Hibernate(context.Background())
	assert.NotErrorIs(t, err, ErrInProgress, "only a configured reason tells an action in progress")
	assert.ErrorContains(t, err, "refused")
}

func TestClientSendsCredentialsOnlyToAPI(t *testing.T) {
	t.Parallel()
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Empty(t, r.Header.Get("Authorization"), "the credentials must not follow a redirect to another host")
		_, _ = w.Write([]byte(`{"status":{"releaseState":"running"}}`))
	}))
	t.Cleanup(elsewhere.Close)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+r.URL.Path, http.StatusFound)
	}))
	t.Cleanup(api.Close)
	client := &Client{BaseURL: api.URL + "/api", HTTP: &http.Client{Transport: bearer{}}}

	_, err := client.Status(context.Background())
	assert.ErrorContains(t, err, "refusing to send the credentials there")
}

// bearer adds credentials to every request, as the transports of AEM Compose do.
type bearer struct{}

func (bearer) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	request.Header.Set("Authorization", "Bearer secret")
	return http.DefaultTransport.RoundTrip(request)
}

func TestClientTellsAMovedAPI(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/html/releases/status":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>Sign in</html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	_, err := (&Client{BaseURL: server.URL + "/gone", HTTP: http.DefaultClient}).Status(context.Background())
	assert.ErrorContains(t, err, "instance.cloud.devconsole.path", "a 404 of a fixed path tells the API is gone")
	_, err = (&Client{BaseURL: server.URL + "/html", HTTP: http.DefaultClient}).Status(context.Background())
	assert.ErrorContains(t, err, "instance.cloud.devconsole.path", "so does a page instead of JSON")
	_, err = (&Client{BaseURL: server.URL + "/gone", HTTP: http.DefaultClient}).Update(context.Background(), "7")
	assert.NotContains(t, err.Error(), "instance.cloud.devconsole.path", "a missing update is no moved API")
}
