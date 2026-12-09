package pkg_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg"
	"github.com/wttech/aemc/pkg/cfg"
	"github.com/wttech/aemc/pkg/cloudmanager"
)

const (
	cmFixtures      = "cloudmanager/testdata/api"
	cmExecutionPath = "/api/program/1/pipeline/10/execution"
	cmPipelinePath  = "/api/program/1/pipeline/10"
	// cmIdentity is the technical account of the test token; the execution fixtures were started by it.
	cmIdentity = "test-account@techacct.adobe.com"
)

// cmReply is a response the fake Cloud Manager gives: a fixture file, a bare status, or a dropped connection.
type cmReply struct {
	status     int
	file       string
	body       string
	retryAfter string
	drop       bool // the connection is closed without an answer, as when a network fails after the request arrived
}

// fakeCloudManager replays the fixtures: a GET is served from the file mirroring its path (and query, after '~'),
// a route listed in replies gets them in turn, repeating the last one.
type fakeCloudManager struct {
	server   *httptest.Server
	mu       sync.Mutex
	replies  map[string][]cmReply
	served   map[string]int
	requests []*http.Request
	bodies   map[string][]string
}

func newFakeCloudManager(t *testing.T, replies map[string][]cmReply) *fakeCloudManager {
	f := &fakeCloudManager{replies: replies, served: map[string]int{}, bodies: map[string][]string{}}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeCloudManager) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	route := r.Method + " " + r.URL.Path
	body, _ := io.ReadAll(r.Body)
	f.requests = append(f.requests, r)
	f.bodies[route] = append(f.bodies[route], string(body))

	reply := cmReply{status: http.StatusNotFound}
	if queue, ok := f.replies[route]; ok {
		reply = queue[min(f.served[route], len(queue)-1)]
	} else if r.Method == http.MethodGet {
		name := strings.TrimPrefix(r.URL.Path, "/api/")
		if r.URL.RawQuery != "" {
			name += "~" + r.URL.RawQuery
		}
		if _, err := os.Stat(filepath.Join(cmFixtures, name+".json")); err == nil {
			reply = cmReply{file: name}
		}
	}
	f.served[route]++
	if reply.drop {
		conn, _, _ := w.(http.Hijacker).Hijack()
		_ = conn.Close()
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if reply.retryAfter != "" {
		w.Header().Set("Retry-After", reply.retryAfter)
	}
	if reply.file != "" {
		data, err := os.ReadFile(filepath.Join(cmFixtures, reply.file+".json"))
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(max(reply.status, http.StatusOK))
		_, _ = w.Write(data)
		return
	}
	w.WriteHeader(reply.status)
	_, _ = w.Write([]byte(reply.body))
}

func (f *fakeCloudManager) count(route string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.served[route]
}

func (f *fakeCloudManager) bodiesOf(route string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.bodies[route]
}

func (f *fakeCloudManager) firstRequest() *http.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests[0]
}

// cmToken is an access token shaped as IMS issues it, with the 'user_id' claim of the test technical account.
func cmToken(t *testing.T) string {
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": cmIdentity, "type": "access_token"}).SignedString([]byte("test"))
	require.NoError(t, err)
	return token
}

func (f *fakeCloudManager) aem(t *testing.T) *pkg.AEM {
	config := cfg.NewConfig()
	v := config.Values()
	v.Set("cloudmanager.api.entry_url", f.server.URL+"/api/tenants")
	v.Set("cloudmanager.api.retry_wait", time.Millisecond)
	v.Set("cloudmanager.api.retry_max_wait", time.Millisecond)
	v.Set("cloudmanager.credentials", map[string]any{"type": "bearer", "token": cmToken(t), "client_id": "test-client", "org_id": "ORG@AdobeOrg"})
	v.Set("cloudmanager.program", "Acme")
	v.Set("cloudmanager.pipeline", "Dev Deploy")
	v.Set("cloudmanager.environment", "acme-stage")
	v.Set("cloudmanager.execution.interval", time.Millisecond)
	v.Set("cloudmanager.execution.start_skew", 24*time.Hour*365*10) // the fixtures were created long ago
	v.Set("cloudmanager.environment_status.interval", time.Millisecond)
	return pkg.NewAEM(config)
}

type cmFixture struct {
	fake     *fakeCloudManager
	cm       *pkg.CloudManager
	client   *cloudmanager.Client
	program  *cloudmanager.Program
	pipeline *cloudmanager.Pipeline
}

func newCMFixture(t *testing.T, replies map[string][]cmReply) cmFixture {
	t.Helper()
	fake := newFakeCloudManager(t, replies)
	cm := fake.aem(t).CloudManager()
	client, program, pipeline, err := cm.FindPipeline(context.Background(), "", "")
	require.NoError(t, err)
	return cmFixture{fake: fake, cm: cm, client: client, program: program, pipeline: pipeline}
}

func (f cmFixture) run(opts pkg.RunOptions) (pkg.PipelineRun, error) {
	return f.cm.RunPipeline(context.Background(), f.client, *f.pipeline, opts)
}

func (f cmFixture) await(t *testing.T, execution cloudmanager.Execution, until string, timeout time.Duration) (*cloudmanager.Execution, error) {
	t.Helper()
	parsed, err := pkg.ParseExecutionUntil(until)
	require.NoError(t, err)
	return f.cm.AwaitExecution(context.Background(), f.client, *f.pipeline, execution, pkg.AwaitOptions{Until: parsed, Timeout: timeout})
}

func executionReplies(files ...string) []cmReply {
	replies := make([]cmReply, len(files))
	for i, file := range files {
		replies[i] = cmReply{file: "execution/" + file}
	}
	return replies
}

func idle() []cmReply { return []cmReply{{status: http.StatusNotFound}} }

func started() []cmReply {
	return []cmReply{{status: http.StatusCreated, file: "execution/not-started"}}
}

func runAndAwait(t *testing.T, until string, timeout time.Duration, polled ...string) (*cloudmanager.Execution, error) {
	t.Helper()
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath:          idle(),
		"PUT " + cmExecutionPath:          started(),
		"GET " + cmExecutionPath + "/500": executionReplies(polled...),
	})
	run, err := f.run(pkg.RunOptions{IfBusy: pkg.IfBusyFail})
	require.NoError(t, err)
	require.True(t, run.Started)
	return f.await(t, *run.Execution, until, timeout)
}

func exitStatus(err error) string {
	var statusErr pkg.ExitStatusError
	if errors.As(err, &statusErr) {
		return statusErr.ExitStatus()
	}
	return ""
}

func TestCloudManagerNavigation(t *testing.T) {
	t.Parallel()
	fake := newFakeCloudManager(t, nil)
	cm := fake.aem(t).CloudManager()

	programs, err := cm.Programs(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{"Acme", "Acme Sandbox"}, []string{programs[0].Name, programs[1].Name}, "pages are followed, and the 'next' link of the last page is not")

	request := fake.firstRequest()
	assert.Equal(t, "Bearer "+cmToken(t), request.Header.Get("Authorization"))
	assert.Equal(t, "test-client", request.Header.Get("x-api-key"))
	assert.Equal(t, "ORG@AdobeOrg", request.Header.Get("x-gw-ims-org-id"))

	_, environment, err := cm.FindEnvironment(context.Background(), "", "")
	require.NoError(t, err)
	assert.Equal(t, "hibernated", environment.Status)

	_, program, byID, err := cm.FindPipeline(context.Background(), "1", "11")
	require.NoError(t, err)
	assert.Equal(t, "Prod Deploy", byID.Name)
	assert.Equal(t, "main", byID.Ref())
	assert.Equal(t, "acme-ims", program.IMSTenantID, "the tenant is kept for the web addresses")

	_, _, _, err = cm.FindPipeline(context.Background(), "", "Feature")
	assert.ErrorContains(t, err, "pipeline name 'Feature' is ambiguous")
	_, _, _, err = cm.FindPipeline(context.Background(), "", "Missing")
	assert.ErrorContains(t, err, "Dev Deploy (10)")
	_, _, err = cm.FindProgram(context.Background(), "Other")
	assert.ErrorContains(t, err, "program 'Other' not found")
}

func TestCloudManagerIdentityAndURL(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, nil)
	assert.Equal(t, cmIdentity, f.cm.Identity())
	assert.Equal(t, "https://experience.adobe.com/#/@acme-ims/cloud-manager/pipelineexecution.html/program/1/pipeline/10/execution/500",
		f.cm.ExecutionURL(*f.program, cloudmanager.Execution{ID: "500", ProgramID: "1", PipelineID: "10"}))
}

func TestCloudManagerAwaitFinished(t *testing.T) {
	t.Parallel()
	execution, err := runAndAwait(t, "finished", time.Minute, "building", "deploying", "settling", "finished")
	require.NoError(t, err)
	assert.Equal(t, "FINISHED", execution.Status)
}

func TestCloudManagerAwaitFailed(t *testing.T) {
	t.Parallel()
	_, err := runAndAwait(t, "finished", time.Minute, "building", "failed")
	assert.Equal(t, pkg.ExitStatusFailed, exitStatus(err))
	assert.ErrorContains(t, err, "step 'deploy:dev' is 'FAILED'")
}

func TestCloudManagerAwaitCancelled(t *testing.T) {
	t.Parallel()
	_, err := runAndAwait(t, "finished", time.Minute, "cancelled")
	assert.Equal(t, pkg.ExitStatusCancelled, exitStatus(err))
}

func TestCloudManagerAwaitTimeout(t *testing.T) {
	t.Parallel()
	execution, err := runAndAwait(t, "finished", 20*time.Millisecond, "building")
	assert.Equal(t, pkg.ExitStatusTimeout, exitStatus(err))
	assert.Equal(t, "RUNNING", execution.Status, "the last state read is returned")
}

func TestCloudManagerAwaitStep(t *testing.T) {
	t.Parallel()
	execution, err := runAndAwait(t, "waiting", time.Minute, "building", "approval-waiting")
	require.NoError(t, err)
	assert.Equal(t, "RUNNING", execution.Status)

	_, err = runAndAwait(t, "step=approval:prod", time.Minute, "building", "approval-waiting")
	require.NoError(t, err)

	_, err = runAndAwait(t, "step-finished=deploy:stage", time.Minute, "building", "approval-waiting")
	require.NoError(t, err)

	_, err = runAndAwait(t, "step-finished=deploy", time.Minute, "deploy-ambiguous")
	assert.ErrorContains(t, err, "add an environment type, one of: stage, prod")

	_, err = runAndAwait(t, "step=approval:prod", time.Minute, "building", "finished")
	assert.Equal(t, pkg.ExitStatusFailed, exitStatus(err), "an execution ending without the step fails the wait")
	assert.ErrorContains(t, err, "ended with status 'FINISHED' without reaching 'step=approval:prod'")
}

func TestCloudManagerAwaitDeployCommand(t *testing.T) {
	t.Parallel()
	execution, err := runAndAwait(t, "deploy-command=detach:dispatcher1", time.Minute, "ams-detached", "ams-detached", "ams-deploying")
	require.NoError(t, err)
	assert.Equal(t, 2, execution.Steps()[1].Details.CurrentDeployCommandID.Int(), "deploy commands given as a string are read too")
}

func TestCloudManagerAwaitSurvivesPassingFailures(t *testing.T) {
	t.Parallel()
	unavailable := cmReply{status: http.StatusServiceUnavailable}
	polled := []cmReply{{file: "execution/building"}, unavailable, unavailable, unavailable, unavailable, unavailable, {drop: true}, {drop: true}, {drop: true}, {drop: true}, {file: "execution/finished"}}
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath + "/500": polled})

	execution, err := f.await(t, cloudmanager.Execution{ID: "500", Status: "RUNNING"}, "finished", time.Minute)
	require.NoError(t, err, "outages of the API while awaiting are waited out")
	assert.Equal(t, "FINISHED", execution.Status)
}

func TestCloudManagerAwaitStopsOnLastingFailure(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath + "/404": {{status: http.StatusNotFound, body: `{"title":"Execution not found"}`}}})

	started := time.Now()
	_, err := f.await(t, cloudmanager.Execution{ID: "404", Status: "RUNNING"}, "finished", 30*time.Second)
	assert.ErrorContains(t, err, "Execution not found")
	assert.Less(t, time.Since(started), 10*time.Second, "a failure that repeats ends the wait at once, not at the timeout")
}

func TestCloudManagerAwaitTimeoutTellsLastFailure(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath + "/500": {{status: http.StatusBadGateway}}})

	_, err := f.await(t, cloudmanager.Execution{ID: "500", Status: "RUNNING"}, "finished", 30*time.Millisecond)
	assert.Equal(t, pkg.ExitStatusTimeout, exitStatus(err))
	assert.ErrorContains(t, err, "502")
}

func TestCloudManagerAwaitInterrupted(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath + "/500": executionReplies("building")})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	_, err := f.cm.AwaitExecution(ctx, f.client, *f.pipeline, cloudmanager.Execution{ID: "500"}, pkg.AwaitOptions{Until: pkg.ExecutionUntil{Mode: pkg.UntilFinished}, Timeout: time.Hour})
	assert.ErrorContains(t, err, "keeps running in Cloud Manager, follow it again with 'aem cloudmanager execution await --execution 500'")
}

func TestCloudManagerAwaitStart(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: {{status: http.StatusNotFound}, {status: http.StatusNotFound}, {file: "execution/building-other"}}})

	execution, err := f.cm.AwaitStart(context.Background(), f.client, *f.pipeline, time.Minute)
	require.NoError(t, err)
	assert.Equal(t, "ON_COMMIT", execution.Trigger)

	idleFixture := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: idle()})
	_, err = idleFixture.cm.AwaitStart(context.Background(), idleFixture.client, *idleFixture.pipeline, 20*time.Millisecond)
	assert.Equal(t, pkg.ExitStatusTimeout, exitStatus(err))
}

func TestCloudManagerRunBusy(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: executionReplies("building")})

	_, err := f.run(pkg.RunOptions{IfBusy: pkg.IfBusyFail})
	assert.Equal(t, pkg.ExitStatusBusy, exitStatus(err))
	assert.ErrorContains(t, err, "execution '500' (RUNNING)")

	run, err := f.run(pkg.RunOptions{IfBusy: pkg.IfBusyAttach})
	require.NoError(t, err)
	assert.False(t, run.Started)
	assert.Equal(t, "500", run.Execution.ID)
	assert.Zero(t, f.fake.count("PUT "+cmExecutionPath))
}

func TestCloudManagerRunAttachOwn(t *testing.T) {
	t.Parallel()
	own := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: executionReplies("building")})
	run, err := own.run(pkg.RunOptions{IfBusy: pkg.IfBusyAttachOwn})
	require.NoError(t, err, "a repeated job follows what its credentials started")
	assert.False(t, run.Started)

	_, err = own.run(pkg.RunOptions{IfBusy: pkg.IfBusyAttachOwn, Ref: "release/1.2"})
	assert.Equal(t, pkg.ExitStatusBusy, exitStatus(err))
	assert.ErrorContains(t, err, "it builds 'main', not 'release/1.2'")

	other := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: executionReplies("building-other")})
	_, err = other.run(pkg.RunOptions{IfBusy: pkg.IfBusyAttachOwn})
	assert.Equal(t, pkg.ExitStatusBusy, exitStatus(err))
	assert.ErrorContains(t, err, "started by 'ON_COMMIT', not by these credentials")
	assert.Zero(t, other.fake.count("PUT "+cmExecutionPath))
}

func TestCloudManagerRunBusyOnStart(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath: {{status: http.StatusNotFound}, {file: "execution/building-other"}},
		"PUT " + cmExecutionPath: {{status: http.StatusPreconditionFailed}},
	})
	_, err := f.run(pkg.RunOptions{IfBusy: pkg.IfBusyAttachOwn})
	assert.Equal(t, pkg.ExitStatusBusy, exitStatus(err), "another start in the meantime is not taken as this run's")
	assert.ErrorContains(t, err, "not by these credentials")
}

func TestCloudManagerRunRetriesRefusedStart(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath: idle(),
		"PUT " + cmExecutionPath: {{status: http.StatusServiceUnavailable, retryAfter: "0", body: `{"title":"Cloud Manager is in maintenance"}`}, {status: http.StatusTooManyRequests}, {status: http.StatusCreated, file: "execution/not-started"}},
	})
	run, err := f.run(pkg.RunOptions{IfBusy: pkg.IfBusyFail})
	require.NoError(t, err, "503 and 429 tell that nothing started, so the start is repeated")
	assert.True(t, run.Started)
	assert.Equal(t, 3, f.fake.count("PUT "+cmExecutionPath))
}

func TestCloudManagerRunAdoptsStartWithLostAnswer(t *testing.T) {
	t.Parallel()
	for name, lost := range map[string]cmReply{"dropped": {drop: true}, "bad gateway": {status: http.StatusBadGateway}, "gateway timeout": {status: http.StatusGatewayTimeout}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newCMFixture(t, map[string][]cmReply{
				"GET " + cmExecutionPath: {{status: http.StatusNotFound}, {file: "execution/not-started"}},
				"PUT " + cmExecutionPath: {lost},
			})
			run, err := f.run(pkg.RunOptions{IfBusy: pkg.IfBusyFail})
			require.NoError(t, err)
			assert.True(t, run.Started)
			assert.Equal(t, "500", run.Execution.ID)
			assert.Equal(t, 1, f.fake.count("PUT "+cmExecutionPath), "a start whose outcome is unknown is never repeated")
		})
	}
}

func TestCloudManagerRunDoesNotAdoptOthersAfterLostAnswer(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath: {{status: http.StatusNotFound}, {file: "execution/building-other"}},
		"PUT " + cmExecutionPath: {{drop: true}},
	})
	_, err := f.run(pkg.RunOptions{IfBusy: pkg.IfBusyFail})
	assert.ErrorContains(t, err, "cannot tell whether pipeline 'Dev Deploy' started")
}

func TestCloudManagerRunWithRef(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"PATCH " + cmPipelinePath: {{file: "program/1/pipeline/10"}},
		"PUT " + cmExecutionPath:  {{status: http.StatusBadRequest, body: `{"title":"Pipeline execution failed","status":400}`}},
	})
	run, err := f.run(pkg.RunOptions{Ref: "release/1.2", IfBusy: pkg.IfBusyFail})
	assert.ErrorContains(t, err, "Pipeline execution failed")
	assert.Equal(t, "main", run.PreviousRef, "the previous ref is known even when the start fails, so a job can restore it")
	assert.JSONEq(t, `{"phases":[{"name":"BUILD_1","type":"BUILD","repositoryId":"7","branch":"release/1.2"}]}`, f.fake.bodiesOf("PATCH " + cmPipelinePath)[0])
	assert.False(t, run.RefRestored, "without '--ref-restore' the ref stays as asked")
	assert.Len(t, f.fake.bodiesOf("PATCH "+cmPipelinePath), 1)
}

func TestCloudManagerRunRestoresRefWhenNotStarted(t *testing.T) {
	t.Parallel()
	for name, refused := range map[string]map[string][]cmReply{
		"refused":            {"PUT " + cmExecutionPath: {{status: http.StatusForbidden}}},
		"busy, not followed": {"PUT " + cmExecutionPath: {{status: http.StatusPreconditionFailed}}, "GET " + cmExecutionPath: {{status: http.StatusNotFound}, {file: "execution/building-other"}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			refused["PATCH "+cmPipelinePath] = []cmReply{{file: "program/1/pipeline/10"}}
			f := newCMFixture(t, refused)
			run, err := f.run(pkg.RunOptions{Ref: "release/1.2", IfBusy: pkg.IfBusyAttachOwn, RefRestore: pkg.RefRestorePrevious})
			require.Error(t, err)
			assert.True(t, run.RefRestored)
			patches := f.fake.bodiesOf("PATCH " + cmPipelinePath)
			require.Len(t, patches, 2)
			assert.Contains(t, patches[1], `"branch":"main"`, "no build of this run takes the ref, so it is put back at once")
		})
	}
}

func TestCloudManagerRunKeepsRefWhenStartUnknown(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"PATCH " + cmPipelinePath: {{file: "program/1/pipeline/10"}},
		"PUT " + cmExecutionPath:  {{drop: true}},
		"GET " + cmExecutionPath:  {{status: http.StatusNotFound}},
	})
	run, err := f.run(pkg.RunOptions{Ref: "release/1.2", IfBusy: pkg.IfBusyFail, RefRestore: pkg.RefRestorePrevious})
	assert.ErrorContains(t, err, "cannot tell whether")
	assert.False(t, run.RefRestored, "a start that may have happened builds the ref, so it is not taken away")
	assert.Len(t, f.fake.bodiesOf("PATCH "+cmPipelinePath), 1)
}

func TestCloudManagerRefGuard(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"PATCH " + cmPipelinePath:         {{file: "program/1/pipeline/10"}},
		"GET " + cmExecutionPath + "/500": executionReplies("building-release", "deploying-release", "finished"),
	})
	guard := f.cm.NewRefGuard(context.Background(), f.client, *f.pipeline, "release/1.2", "main")
	execution, err := f.cm.AwaitExecution(context.Background(), f.client, *f.pipeline, cloudmanager.Execution{ID: "500"}, pkg.AwaitOptions{
		Until: pkg.ExecutionUntil{Mode: pkg.UntilStepFinished, Action: "deploy", EnvironmentType: "dev"}, Timeout: time.Minute, Watch: guard.Watch,
	})
	require.NoError(t, err)
	guard.Finish(execution)
	assert.True(t, guard.Restored())
	patches := f.fake.bodiesOf("PATCH " + cmPipelinePath)
	require.Len(t, patches, 1, "the ref is restored once, after the build took the code")
	assert.Contains(t, patches[0], `"branch":"main"`)
}

func TestCloudManagerRefGuardMismatch(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath + "/500": executionReplies("building")})
	guard := f.cm.NewRefGuard(context.Background(), f.client, *f.pipeline, "release/1.2", "")
	_, err := f.cm.AwaitExecution(context.Background(), f.client, *f.pipeline, cloudmanager.Execution{ID: "500"}, pkg.AwaitOptions{
		Until: pkg.ExecutionUntil{Mode: pkg.UntilFinished}, Timeout: time.Minute, Watch: guard.Watch,
	})
	assert.Equal(t, pkg.ExitStatusFailed, exitStatus(err))
	assert.ErrorContains(t, err, "builds 'main' instead of the requested 'release/1.2'")
}

func TestCloudManagerRefGuardMismatchKeepsOthersChange(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"PATCH " + cmPipelinePath:         {{file: "program/1/pipeline/10"}},
		"GET " + cmExecutionPath + "/500": executionReplies("building-release"),
	})
	guard := f.cm.NewRefGuard(context.Background(), f.client, *f.pipeline, "feature", "main")
	execution, err := f.cm.AwaitExecution(context.Background(), f.client, *f.pipeline, cloudmanager.Execution{ID: "500"}, pkg.AwaitOptions{
		Until: pkg.ExecutionUntil{Mode: pkg.UntilFinished}, Timeout: time.Minute, Watch: guard.Watch,
	})
	guard.Finish(execution)
	assert.Equal(t, pkg.ExitStatusFailed, exitStatus(err))
	assert.False(t, guard.Restored())
	assert.Zero(t, f.fake.count("PATCH "+cmPipelinePath), "someone else set the ref meanwhile; restoring would undo it")
}

func TestCloudManagerRefGuardNotRestoredBeforeBuild(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"PATCH " + cmPipelinePath: {{file: "program/1/pipeline/10"}}})
	guard := f.cm.NewRefGuard(context.Background(), f.client, *f.pipeline, "release/1.2", "main")
	notStarted := cloudmanager.Execution{ID: "500", Status: "RUNNING"}
	require.NoError(t, guard.Watch(notStarted))
	guard.Finish(&notStarted)
	assert.False(t, guard.Restored(), "restoring before the build took the code would build the previous ref")
	assert.Zero(t, f.fake.count("PATCH "+cmPipelinePath))
}

func TestCloudManagerRetriesTransientErrors(t *testing.T) {
	t.Parallel()
	fake := newFakeCloudManager(t, map[string][]cmReply{
		"GET /api/tenants": {{status: http.StatusServiceUnavailable}, {drop: true}, {file: "tenants"}},
	})
	programs, err := fake.aem(t).CloudManager().Programs(context.Background())
	require.NoError(t, err)
	assert.Len(t, programs, 2)
	assert.Equal(t, 3, fake.count("GET /api/tenants"))
}

func TestCloudManagerAwaitEnvironmentTimeout(t *testing.T) {
	t.Parallel()
	fake := newFakeCloudManager(t, nil)
	environment, err := fake.aem(t).CloudManager().AwaitEnvironment(context.Background(), "", "", 20*time.Millisecond)
	assert.Equal(t, pkg.ExitStatusTimeout, exitStatus(err))
	assert.Equal(t, "hibernated", environment.Status)
}

func TestCloudManagerAwaitEnvironmentSurvivesPassingFailures(t *testing.T) {
	t.Parallel()
	unavailable := cmReply{status: http.StatusServiceUnavailable}
	fake := newFakeCloudManager(t, map[string][]cmReply{
		"GET /api/program/1/environments": {unavailable, unavailable, unavailable, unavailable, {file: "program/1/environments"}},
	})
	_, err := fake.aem(t).CloudManager().AwaitEnvironment(context.Background(), "", "", 300*time.Millisecond)
	assert.Equal(t, pkg.ExitStatusTimeout, exitStatus(err), "a failure before the first read is waited out too")
	assert.Greater(t, fake.count("GET /api/program/1/environments"), 4)

	_, err = fake.aem(t).CloudManager().AwaitEnvironment(context.Background(), "", "missing", time.Minute)
	assert.ErrorContains(t, err, "missing", "an environment that does not exist is not waited for")
	assert.NotEqual(t, pkg.ExitStatusTimeout, exitStatus(err))
}

func TestParseExecutionUntil(t *testing.T) {
	t.Parallel()
	valid := map[string]pkg.ExecutionUntil{
		"finished":                          {Mode: pkg.UntilFinished},
		"waiting":                           {Mode: pkg.UntilWaiting},
		"step=approval":                     {Mode: pkg.UntilStep, Action: "approval"},
		"step-finished=deploy:stage":        {Mode: pkg.UntilStepFinished, Action: "deploy", EnvironmentType: "stage"},
		"deploy-command=detach:dispatcher1": {Mode: pkg.UntilDeployCommand, CommandType: "detach", CommandInstance: "dispatcher1"},
	}
	for value, expected := range valid {
		until, err := pkg.ParseExecutionUntil(value)
		require.NoError(t, err, value)
		assert.Equal(t, expected, until)
		assert.Equal(t, value, until.String())
	}
	for _, value := range []string{"", "done", "finished=x", "step=", "step=:stage", "deploy-command=detach", "deploy-command=:x"} {
		_, err := pkg.ParseExecutionUntil(value)
		assert.Error(t, err, value)
	}
}

func inMemoryExecution(status string, steps ...cloudmanager.StepState) cloudmanager.Execution {
	execution := cloudmanager.Execution{ID: "500", Status: status}
	execution.Embedded.StepStates = steps
	return execution
}

func builtExecution() cloudmanager.Execution {
	return inMemoryExecution("RUNNING", cloudmanager.StepState{Action: "build", Status: "FINISHED", Branch: "release/1.2"})
}

func TestCloudManagerRefGuardRestoresAfterInterruption(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"PATCH " + cmPipelinePath: {{file: "program/1/pipeline/10"}}})
	ctx, cancel := context.WithCancel(context.Background())
	guard := f.cm.NewRefGuard(ctx, f.client, *f.pipeline, "release/1.2", "main")
	cancel() // the CI job was cancelled
	execution := builtExecution()
	guard.Finish(&execution)
	assert.True(t, guard.Restored(), "an interruption must not leave the pipeline at the temporary ref")
}

func TestCloudManagerRefGuardFinishReadsAgain(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"PATCH " + cmPipelinePath:         {{file: "program/1/pipeline/10"}},
		"GET " + cmExecutionPath + "/500": executionReplies("deploying-release"),
	})
	guard := f.cm.NewRefGuard(context.Background(), f.client, *f.pipeline, "release/1.2", "main")
	lastRead := inMemoryExecution("RUNNING", cloudmanager.StepState{Action: "build", Status: "RUNNING"})
	guard.Finish(&lastRead)
	assert.True(t, guard.Restored(), "the build may have finished since the last read")
}

func TestCloudManagerRefGuardRetriesFailedRestore(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"PATCH " + cmPipelinePath: {{status: http.StatusConflict}, {file: "program/1/pipeline/10"}}})
	guard := f.cm.NewRefGuard(context.Background(), f.client, *f.pipeline, "release/1.2", "main")
	execution := builtExecution()
	require.NoError(t, guard.Watch(execution))
	assert.False(t, guard.Restored())
	guard.Finish(&execution)
	assert.True(t, guard.Restored(), "one failed attempt is not the last")
	assert.Equal(t, 2, f.fake.count("PATCH "+cmPipelinePath))
}

func TestCloudManagerRefGuardKeepsChangeAfterBuild(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmPipelinePath: {{file: "program/1/pipeline/10-changed"}}})
	guard := f.cm.NewRefGuard(context.Background(), f.client, *f.pipeline, "release/1.2", "main")
	execution := builtExecution()
	require.NoError(t, guard.Watch(execution))
	guard.Finish(&execution)
	assert.False(t, guard.Restored())
	assert.Zero(t, f.fake.count("PATCH "+cmPipelinePath), "the pipeline was repointed during the build; restoring would undo that")
}

func TestCloudManagerRunRestoreTarget(t *testing.T) {
	t.Parallel()
	replies := func() map[string][]cmReply {
		return map[string][]cmReply{"GET " + cmExecutionPath: {{file: "execution/building-release"}}}
	}
	run, err := newCMFixture(t, replies()).run(pkg.RunOptions{Ref: "release/1.2", IfBusy: pkg.IfBusyAttachOwn, RefRestore: "main"})
	require.NoError(t, err)
	assert.Equal(t, "main", run.RestoreRef, "a retried job that attaches still knows where to restore when told")

	run, err = newCMFixture(t, replies()).run(pkg.RunOptions{Ref: "release/1.2", IfBusy: pkg.IfBusyAttachOwn, RefRestore: pkg.RefRestorePrevious})
	require.NoError(t, err)
	assert.Empty(t, run.RestoreRef, "an attached run did not change the ref, so it does not know the previous one")
}

func TestCloudManagerRunRefNeedsBuild(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: idle()})
	pipeline := *f.pipeline
	pipeline.Phases = lo.Filter(pipeline.Phases, func(phase cloudmanager.PipelinePhase, _ int) bool { return phase.Type != cloudmanager.PhaseBuild })
	_, err := f.cm.RunPipeline(context.Background(), f.client, pipeline, pkg.RunOptions{Ref: "release/1.2", IfBusy: pkg.IfBusyFail})
	assert.ErrorContains(t, err, "builds no code from git")
	assert.Zero(t, f.fake.count("PATCH "+cmPipelinePath))
	assert.Zero(t, f.fake.count("PUT "+cmExecutionPath))
}

func TestCloudManagerRunStartWithoutExecution(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath: {{status: http.StatusNotFound}, {file: "execution/not-started"}},
		"PUT " + cmExecutionPath: {{status: http.StatusCreated, body: "{}"}},
	})
	run, err := f.run(pkg.RunOptions{IfBusy: pkg.IfBusyFail})
	require.NoError(t, err, "an answer naming no execution is treated as lost, and the running one is read instead")
	assert.Equal(t, "500", run.Execution.ID)
	assert.Equal(t, 1, f.fake.count("PUT "+cmExecutionPath))
}

func TestCloudManagerAwaitCancelledByStep(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, nil)
	for name, execution := range map[string]cloudmanager.Execution{
		"step first":      inMemoryExecution("RUNNING", cloudmanager.StepState{Action: "deploy", EnvironmentType: "prod", Status: "CANCELLED"}),
		"execution first": inMemoryExecution("CANCELLING", cloudmanager.StepState{Action: "deploy", EnvironmentType: "prod", Status: "FAILED"}),
	} {
		_, err := f.await(t, execution, "step-finished=deploy:prod", time.Minute)
		assert.Equal(t, pkg.ExitStatusCancelled, exitStatus(err), "%s: a cancellation is told as such whichever status the read caught first", name)
	}
}

func TestCloudManagerAwaitStepPassedBefore(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, nil)
	approved := inMemoryExecution("RUNNING", cloudmanager.StepState{Action: "approval", EnvironmentType: "prod", Status: "FINISHED"})
	_, err := f.await(t, approved, "step=approval:prod", time.Minute)
	assert.NoError(t, err, "a retried job awaiting an approval already given goes on")
}

func TestCloudManagerAwaitStopsOnTokenFailure(t *testing.T) {
	t.Parallel()
	fake := newFakeCloudManager(t, map[string][]cmReply{"POST /ims/token/v3": {{status: http.StatusUnauthorized, body: `{"error":"invalid_client"}`}}})
	aem := fake.aem(t)
	v := aem.Config().Values()
	v.Set("cloudmanager.credentials", map[string]any{"type": "oauth", "client_id": "wrong", "client_secret": "wrong", "org_id": "ORG@AdobeOrg"})
	v.Set("cloudmanager.ims.endpoint", fake.server.URL)
	client, err := aem.CloudManager().Client()
	require.NoError(t, err)
	started := time.Now()
	_, err = aem.CloudManager().AwaitExecution(context.Background(), client, cloudmanager.Pipeline{Links: cloudmanager.Links{"http://ns.adobe.com/adobecloud/rel/execution/id": {Href: cmExecutionPath + "/{executionId}", Templated: true}}},
		inMemoryExecution("RUNNING"), pkg.AwaitOptions{Until: pkg.ExecutionUntil{Mode: pkg.UntilFinished}, Timeout: 30 * time.Second})
	assert.ErrorIs(t, err, cloudmanager.ErrToken)
	assert.NotEqual(t, pkg.ExitStatusTimeout, exitStatus(err), "credentials that are refused will not pass")
	assert.Less(t, time.Since(started), 10*time.Second)
}

func TestCloudManagerPagingEndsOnRepeatedPage(t *testing.T) {
	t.Parallel()
	fake := newFakeCloudManager(t, map[string][]cmReply{"GET /api/tenants": {{status: http.StatusOK, body: `{"_embedded":{"tenants":[{"id":"acme","_links":{"http://ns.adobe.com/adobecloud/rel/programs":{"href":"/api/tenant/acme/programs"}}}]},"_links":{"next":{"href":"/api/tenants"}}}`}}})
	programs, err := fake.aem(t).CloudManager().Programs(context.Background())
	require.NoError(t, err)
	assert.NotEmpty(t, programs)
	assert.Equal(t, 1, fake.count("GET /api/tenants"), "a page read before ends the paging")
}
