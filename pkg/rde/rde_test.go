package rde

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg/cm"
	"github.com/wttech/aemc/pkg/devconsole"
)

// reply is an answer of the fake RDE: a status, a body and headers.
type reply struct {
	status     int
	body       string
	retryAfter string
	location   string
}

// fakeRDE replays the AEM Developer Console API of an RDE and the Azure Files share uploads go to; a route gets its replies
// in turn, repeating the last one. The payloads follow those Adobe's 'aio aem rde' plugin handles; IDs are synthetic.
type fakeRDE struct {
	server   *httptest.Server
	mu       sync.Mutex
	replies  map[string][]reply
	served   map[string]int
	bodies   map[string][]string
	uploaded []byte
}

const apiPath = "/devconsole"

func newFakeRDE(t *testing.T, replies map[string][]reply) *fakeRDE {
	f := &fakeRDE{replies: replies, served: map[string]int{}, bodies: map[string][]string{}}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeRDE) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	if strings.HasPrefix(r.URL.Path, "/share/") {
		f.serveShare(w, r, body)
		return
	}
	route := r.Method + " " + strings.TrimPrefix(r.URL.Path, apiPath)
	if r.URL.RawQuery != "" {
		route += "?" + r.URL.RawQuery
	}
	f.bodies[route] = append(f.bodies[route], string(body))
	answer := reply{status: http.StatusNotFound}
	if queue, ok := f.replies[route]; ok {
		answer = queue[min(f.served[route], len(queue)-1)]
	}
	f.served[route]++
	if answer.retryAfter != "" {
		w.Header().Set("Retry-After", answer.retryAfter)
	}
	if answer.location != "" {
		w.Header().Set("Location", strings.ReplaceAll(answer.location, "{server}", f.server.URL))
	}
	w.WriteHeader(max(answer.status, http.StatusOK))
	_, _ = w.Write([]byte(answer.body))
}

// serveShare takes the two calls of an Azure Files upload: creating the file of a size, then writing its ranges.
func (f *fakeRDE) serveShare(w http.ResponseWriter, r *http.Request, body []byte) {
	if r.URL.Query().Get("sig") != "secret" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	switch {
	case r.Method == http.MethodPut && r.URL.Query().Get("comp") == "range":
		f.uploaded = append(f.uploaded, body...)
	case r.Method == http.MethodPut && r.Header.Get("x-ms-type") == "file":
		f.uploaded = nil
	default:
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (f *fakeRDE) count(route string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.served[route]
}

func (f *fakeRDE) bodiesOf(route string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.bodies[route]
}

func (f *fakeRDE) rde() RDE {
	return RDE{
		Name: "acme-rde",
		Client: &devconsole.Client{BaseURL: f.server.URL + apiPath, HTTP: f.server.Client(), States: devconsole.States{
			ReleaseRunning: []string{"running"}, ReleaseHibernated: []string{"hibernated"},
			TierRunning: []string{"running"}, TierStarting: []string{"starting"}, TierStopped: []string{"stopped"}, TierUpdating: []string{"updating"},
		}},
		Upload: f.server.Client(),
		Settings: Settings{
			Interval: time.Millisecond, RetryAfterMax: time.Millisecond, LogWait: time.Second, LogInterval: time.Millisecond,
			RestartSettle: time.Second, RequestTimeout: time.Second,
			Statuses: devconsole.UpdateStatuses{
				Pending: []string{"waiting", "processing"}, Success: []string{"completed"}, Staged: []string{"staged"}, Failure: []string{"failed"},
			},
			BusyReasons: []string{"Deployment in progress", "Concurrent modification"},
		},
	}
}

const (
	artifactsPage1 = `{"status":"Ready","cursor":"c2","items":[
		{"id":"b1","updateId":"3","service":"author","type":"osgi-bundle","metadata":{"name":"acme.all-1.0.0.zip","bundleSymbolicName":"com.acme.core","bundleVersion":"1.0.0"}},
		{"id":"b2","updateId":"3","service":"publish","type":"osgi-bundle","metadata":{"name":"acme.all-1.0.0.zip","bundleSymbolicName":"com.acme.core","bundleVersion":"1.0.0"}}]}`
	artifactsPage2 = `{"status":"Ready","items":[
		{"id":"c1","updateId":4,"service":"author","type":"osgi-config","metadata":{"name":"com.acme.Service.cfg.json","configPid":"com.acme.Service"}}]}`
	updateCreated = `{"updateId":7}`
)

func update(status string) string {
	return `{"updateId":7,"action":"install","status":"` + status + `","type":"osgi-config","metadata":{"name":"com.acme.Service.cfg.json"},"services":["author","publish"],"user":"dev@acme.example","timestamps":{"received":"2026-12-15T08:00:00Z"}}`
}

func TestRDEStatusFollowsPages(t *testing.T) {
	t.Parallel()
	fake := newFakeRDE(t, map[string][]reply{
		"GET /rde-updates/artifacts":           {{body: artifactsPage1}},
		"GET /rde-updates/artifacts?cursor=c2": {{body: artifactsPage2}},
	})
	artifacts, err := fake.rde().Status(context.Background())
	require.NoError(t, err)
	assert.Equal(t, devconsole.StatusReady, artifacts.Status)
	require.Len(t, artifacts.Items, 3)
	assert.Equal(t, "com.acme.core-1.0.0", artifacts.Items[0].Label())
	assert.Equal(t, devconsole.ID("4"), artifacts.Items[2].UpdateID, "an ID given as a number")
	assert.Equal(t, "com.acme.Service", artifacts.Items[2].Label())
}

func TestRDEInstallAwaitsUpdate(t *testing.T) {
	t.Parallel()
	fake := newFakeRDE(t, map[string][]reply{
		"POST /rde-updates":  {{status: http.StatusCreated, body: updateCreated, location: "{server}/share/7/com.acme.Service.cfg.json?sv=2026&sig=secret"}},
		"PUT /rde-updates/7": {{body: update("processing"), retryAfter: "0"}},
		"GET /rde-updates/7": {{body: update("processing"), retryAfter: "1"}, {body: update("completed")}},
		// the log of an applied update may appear only a while later (Adobe behavior rde-update-log-late)
		"GET /rde-updates/7/logs": {{status: http.StatusNotFound}, {body: "Installing com.acme.Service\nInstalled\n"}},
	})
	file := filepath.Join(t.TempDir(), "com.acme.Service.cfg.json")
	require.NoError(t, os.WriteFile(file, []byte(`{"enabled":true}`), 0o644))
	source, err := Prepare(file, "", "", nil)
	require.NoError(t, err)

	result, err := fake.rde().Install(context.Background(), *source, InstallOptions{Service: "author", Timeout: time.Minute})
	require.NoError(t, err)
	assert.Equal(t, "completed", result.Status)
	assert.Equal(t, []string{"Installing com.acme.Service", "Installed"}, result.Logs)
	assert.Equal(t, "install osgi-config com.acme.Service.cfg.json on author, publish", result.Label())
	assert.Equal(t, `{"enabled":true}`, string(fake.uploaded))
	assert.JSONEq(t, `{"service":"author","fileSize":16,"type":"osgi-config","metadata":{"name":"com.acme.Service.cfg.json"},"contentPath":"com.acme.Service.cfg.json"}`, fake.bodiesOf("POST /rde-updates")[0])
	assert.Equal(t, 2, fake.count("GET /rde-updates/7"), "read while the RDE asks to come back")
}

func TestRDEInstallContentFile(t *testing.T) {
	t.Parallel()
	fake := newFakeRDE(t, map[string][]reply{
		"POST /rde-updates":       {{status: http.StatusCreated, body: updateCreated, location: "{server}/share/7/logo.png?sig=secret"}},
		"PUT /rde-updates/7":      {{body: update("completed")}},
		"GET /rde-updates/7/logs": {{body: ""}},
	})
	file := filepath.Join(t.TempDir(), "jcr_root", "content", "acme", "logo.png")
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
	require.NoError(t, os.WriteFile(file, []byte("png"), 0o644))
	source, err := Prepare(file, "", "", nil)
	require.NoError(t, err)

	_, err = fake.rde().Install(context.Background(), *source, InstallOptions{Service: "author", Timeout: time.Minute})
	require.NoError(t, err)
	assert.JSONEq(t, `{"service":"author","fileSize":3,"type":"content-file","metadata":{"name":"logo.png"},"contentPath":"/content/acme/logo.png"}`, fake.bodiesOf("POST /rde-updates")[0])
}

func TestRDEInstallFailed(t *testing.T) {
	t.Parallel()
	fake := newFakeRDE(t, map[string][]reply{
		"POST /rde-updates":       {{status: http.StatusCreated, body: updateCreated, location: "{server}/share/7/a.jar?sig=secret"}},
		"PUT /rde-updates/7":      {{body: update("failed")}},
		"GET /rde-updates/7/logs": {{body: "Bundle com.acme.core cannot be resolved\n"}},
	})
	file := filepath.Join(t.TempDir(), "a.jar")
	require.NoError(t, os.WriteFile(file, []byte("jar"), 0o644))
	source, err := Prepare(file, "", "", nil)
	require.NoError(t, err)
	assert.Equal(t, devconsole.ArtifactBundle, source.Type)

	_, err = fake.rde().Install(context.Background(), *source, InstallOptions{Timeout: time.Minute})
	var failed *UpdateFailedError
	require.ErrorAs(t, err, &failed)
	assert.Equal(t, cm.ExitStatusFailed, failed.ExitStatus())
	assert.ErrorContains(t, err, "cannot be resolved")
}

func TestRDEInstallUnknownStatus(t *testing.T) {
	t.Parallel()
	fake := newFakeRDE(t, map[string][]reply{
		"POST /rde-updates":       {{status: http.StatusCreated, body: updateCreated, location: "{server}/share/7/a.jar?sig=secret"}},
		"PUT /rde-updates/7":      {{body: update("rejected")}},
		"GET /rde-updates/7/logs": {{body: "Bundle refused\n"}},
	})
	file := filepath.Join(t.TempDir(), "a.jar")
	require.NoError(t, os.WriteFile(file, []byte("jar"), 0o644))
	source, err := Prepare(file, "", "", nil)
	require.NoError(t, err)

	_, err = fake.rde().Install(context.Background(), *source, InstallOptions{Timeout: time.Minute})
	assert.ErrorContains(t, err, "unknown status 'rejected'", "a status Adobe adds never passes as success")
	assert.ErrorContains(t, err, "cm.rde.update.status")
}

func TestRDEInstallBusy(t *testing.T) {
	t.Parallel()
	fake := newFakeRDE(t, map[string][]reply{
		// the reason may come as a problem document too
		"POST /rde-updates": {{status: http.StatusConflict, body: `{"title":"Conflict","detail":"Deployment in progress"}`}},
	})
	file := filepath.Join(t.TempDir(), "a.jar")
	require.NoError(t, os.WriteFile(file, []byte("jar"), 0o644))
	source, err := Prepare(file, "", "", nil)
	require.NoError(t, err)

	_, err = fake.rde().Install(context.Background(), *source, InstallOptions{Timeout: time.Minute})
	var busy *BusyError
	require.ErrorAs(t, err, &busy)
	assert.Equal(t, cm.ExitStatusBusy, busy.ExitStatus())
	assert.ErrorContains(t, err, "Deployment in progress")
}

func TestRDEInstallTimeout(t *testing.T) {
	t.Parallel()
	fake := newFakeRDE(t, map[string][]reply{
		"POST /rde-updates":  {{status: http.StatusCreated, body: updateCreated, location: "{server}/share/7/a.jar?sig=secret"}},
		"PUT /rde-updates/7": {{body: update("waiting")}},
		"GET /rde-updates/7": {{body: update("processing"), retryAfter: "1"}},
	})
	file := filepath.Join(t.TempDir(), "a.jar")
	require.NoError(t, os.WriteFile(file, []byte("jar"), 0o644))
	source, err := Prepare(file, "", "", nil)
	require.NoError(t, err)

	_, err = fake.rde().Install(context.Background(), *source, InstallOptions{Timeout: 20 * time.Millisecond})
	var timeout *cm.AwaitTimeoutError
	require.ErrorAs(t, err, &timeout)
	assert.Equal(t, cm.ExitStatusTimeout, timeout.ExitStatus())
}

func TestRDEUploadHidesSignature(t *testing.T) {
	t.Parallel()
	fake := newFakeRDE(t, map[string][]reply{
		"POST /rde-updates": {{status: http.StatusCreated, body: updateCreated, location: "{server}/share/7/a.jar?sv=2026&sig=wrong"}},
	})
	file := filepath.Join(t.TempDir(), "a.jar")
	require.NoError(t, os.WriteFile(file, []byte("jar"), 0o644))
	source, err := Prepare(file, "", "", nil)
	require.NoError(t, err)

	_, err = fake.rde().Install(context.Background(), *source, InstallOptions{Timeout: time.Minute})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "/share/7/a.jar")
	assert.NotContains(t, err.Error(), "sig=wrong")
}

func TestRDEDeleteEveryMatch(t *testing.T) {
	t.Parallel()
	deleted := `{"updateId":"9","action":"delete","status":"completed","deletedArtifact":{"id":"b1","service":"author","type":"osgi-bundle","metadata":{"bundleSymbolicName":"com.acme.core","bundleVersion":"1.0.0"}}}`
	fake := newFakeRDE(t, map[string][]reply{
		"GET /rde-updates/artifacts":           {{body: artifactsPage1}},
		"GET /rde-updates/artifacts?cursor=c2": {{body: artifactsPage2}},
		"DELETE /rde-updates/artifacts/b1":     {{body: `{"updateId":"9"}`, retryAfter: "1"}},
		"DELETE /rde-updates/artifacts/b2":     {{body: `{"updateId":"9"}`, retryAfter: "1"}},
		"GET /rde-updates/9":                   {{body: deleted}},
		"GET /rde-updates/9/logs":              {{body: "Uninstalled\n"}},
	})
	updates, err := fake.rde().Delete(context.Background(), "com.acme.core", DeleteOptions{Timeout: time.Minute})
	require.NoError(t, err)
	require.Len(t, updates, 2, "author and publish")
	assert.Equal(t, "delete osgi-bundle com.acme.core-1.0.0", updates[0].Label())

	updates, err = fake.rde().Delete(context.Background(), "com.acme.core", DeleteOptions{Service: "publish", Type: devconsole.ArtifactConfig, Timeout: time.Minute})
	require.NoError(t, err, "nothing to delete")
	assert.Empty(t, updates)
	assert.Equal(t, 1, fake.count("DELETE /rde-updates/artifacts/b2"))
}

// a release still reads running right after a restart (Adobe behavior rde-restart-lag)
func TestRDERestartAwaitsNewRelease(t *testing.T) {
	t.Parallel()
	release := func(state string) reply {
		return reply{body: `{"status":{"releaseState":"` + state + `","tiers":{"author":{"enabled":true,"desired":1,"available":1,"state":"running"}}}}`}
	}
	fake := newFakeRDE(t, map[string][]reply{
		"POST /rde-runtime/restart": {{status: http.StatusCreated, body: `{}`}},
		"GET /releases/status":      {release("running"), release("running"), release("starting"), release("running")},
	})
	require.NoError(t, fake.rde().Restart(context.Background(), time.Minute))
	assert.Equal(t, 4, fake.count("GET /releases/status"), "not taken as restarted while it still runs the old release")

	settled := newFakeRDE(t, map[string][]reply{
		"POST /rde-runtime/reset": {{status: http.StatusCreated, body: `{}`}},
		"GET /releases/status":    {release("running")},
	})
	env := settled.rde()
	env.Settings.RestartSettle = 10 * time.Millisecond
	require.NoError(t, env.ResetRuntime(context.Background(), true, false, time.Minute), "a restart too quick to be seen ends after the settle time")
	assert.JSONEq(t, `{"keep-mutable-content":true,"force":false}`, settled.bodiesOf("POST /rde-runtime/reset")[0])
}

// a service holds only a few log configurations and refuses another one with 405 (Adobe behavior rde-log-limit)
func TestRDEFollowLogReplacesOldest(t *testing.T) {
	t.Parallel()
	fake := newFakeRDE(t, map[string][]reply{
		"POST /runtime/author/logs":              {{status: http.StatusMethodNotAllowed}, {status: http.StatusMethodNotAllowed}, {status: http.StatusCreated, body: `{"id":"l3"}`}},
		"GET /runtime/author/logs":               {{body: `{"items":[{"id":"l1","names":[{"logger":"com.old","level":"DEBUG"}]},{"id":"l2","names":[{"logger":"","level":"INFO"}]}]}`}},
		"DELETE /runtime/author/logs/l1":         {{}},
		"DELETE /runtime/author/logs/l3":         {{}},
		"GET /runtime/author/logs/l3/tail":       {{body: "08:00:00 *INFO* first\r\n08:00:01 *DEBUG* second\n"}, {body: ""}},
		"GET /runtime/publish/logs/missing/tail": {{status: http.StatusNotFound}},
	})
	opts := LogOptions{Service: "author", Loggers: []devconsole.Logger{{Name: "com.acme", Level: "DEBUG"}}, Duration: 50 * time.Millisecond}

	err := fake.rde().FollowLog(context.Background(), opts, func(string) {})
	assert.ErrorContains(t, err, "remove the oldest with '--replace'")
	assert.ErrorContains(t, err, "debug=com.old; info=<root>")

	var lines []string
	opts.Replace = true
	require.NoError(t, fake.rde().FollowLog(context.Background(), opts, func(line string) { lines = append(lines, line) }))
	assert.Equal(t, []string{"08:00:00 *INFO* first", "08:00:01 *DEBUG* second"}, lines)
	assert.Equal(t, 1, fake.count("DELETE /runtime/author/logs/l1"), "the oldest replaced")
	assert.Equal(t, 1, fake.count("DELETE /runtime/author/logs/l3"), "its own removed at the end")
	assert.JSONEq(t, `{"names":[{"logger":"com.acme","level":"DEBUG"}]}`, fake.bodiesOf("POST /runtime/author/logs")[2])
}

// the runtime endpoints, logs among them, refuse a client ID missing from the environment's API allowlist (Adobe behavior rde-runtime-allowlist)
func TestRDEFollowLogTellsAllowlist(t *testing.T) {
	t.Parallel()
	fake := newFakeRDE(t, map[string][]reply{
		"POST /runtime/author/logs": {{status: http.StatusForbidden, body: `{"type":"https://api.adobeaemcloud.com/adobe/meta/errors/unauthorized","title":"Forbidden","status":403,"detail":"IMS Client ID not allowlisted. Allowlist the Client ID using the Configuration Pipeline."}`}},
	})
	err := fake.rde().FollowLog(context.Background(), LogOptions{Service: "author", Duration: time.Millisecond}, func(string) {})
	assert.ErrorContains(t, err, "IMS Client ID not allowlisted")
	assert.ErrorContains(t, err, "'allowedClientIDs' in a configuration of kind 'API'")
}

func TestParseLogger(t *testing.T) {
	t.Parallel()
	logger, err := ParseLogger("debug=com.acme")
	require.NoError(t, err)
	assert.Equal(t, devconsole.Logger{Name: "com.acme", Level: "DEBUG"}, logger)
	logger, err = ParseLogger("info=")
	require.NoError(t, err)
	assert.Equal(t, devconsole.Logger{Level: "INFO"}, logger)
	_, err = ParseLogger("com.acme")
	assert.Error(t, err)
	_, err = ParseLogger("verbose=com.acme")
	assert.Error(t, err)
}

func TestUpdateIDAndServicesShapes(t *testing.T) {
	t.Parallel()
	var id devconsole.ID
	require.NoError(t, id.UnmarshalJSON([]byte(`12`)))
	assert.Equal(t, devconsole.ID("12"), id)
	var services devconsole.Services
	require.NoError(t, services.UnmarshalJSON([]byte(`"author"`)))
	assert.Equal(t, devconsole.Services{"author"}, services)
}
