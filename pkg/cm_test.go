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
	"github.com/wttech/aemc/pkg/cm"
)

const (
	cmFixtures      = "cm/testdata/api"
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
		// '{server}' in a fixture is the fake's own address, e.g. the author host of an RDE it also serves
		_, _ = w.Write([]byte(strings.ReplaceAll(string(data), "{server}", f.server.URL)))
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

func (f *fakeCloudManager) lastRequest() *http.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests[len(f.requests)-1]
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
	v.Set("cm.api.entry_url", f.server.URL+"/api/tenants")
	v.Set("cm.api.retry_wait", time.Millisecond)
	v.Set("cm.api.retry_max_wait", time.Millisecond)
	v.Set("cm.credentials", map[string]any{"type": "bearer", "token": cmToken(t), "client_id": "test-client", "org_id": "ORG@AdobeOrg"})
	v.Set("cm.program.default", "Acme")
	v.Set("cm.pipeline.default", "Dev Deploy")
	v.Set("cm.environment.default", "acme-stage")
	v.Set("cm.execution.interval", time.Millisecond)
	v.Set("cm.execution.start_skew", 24*time.Hour*365*10) // the fixtures were created long ago
	v.Set("cm.environment.interval", time.Millisecond)
	v.Set("cm.execution.step.log.interval", time.Millisecond)
	v.Set("cm.environment.log.interval", time.Millisecond)
	return pkg.NewAEM(config)
}

type cmFixture struct {
	fake     *fakeCloudManager
	manager  *pkg.CloudManager
	client   *cm.Client
	program  *cm.Program
	pipeline *cm.Pipeline
}

func newCMFixture(t *testing.T, replies map[string][]cmReply) cmFixture {
	t.Helper()
	fake := newFakeCloudManager(t, replies)
	manager := fake.aem(t).CloudManager()
	client, program, pipeline, err := manager.FindPipeline(context.Background(), "", "")
	require.NoError(t, err)
	return cmFixture{fake: fake, manager: manager, client: client, program: program, pipeline: pipeline}
}

func (f cmFixture) run(opts cm.RunOptions) (cm.PipelineRun, error) {
	return f.manager.RunPipeline(context.Background(), f.client, *f.pipeline, opts)
}

func (f cmFixture) await(t *testing.T, execution cm.Execution, until string, timeout time.Duration) (*cm.Execution, error) {
	t.Helper()
	parsed, err := cm.ParseExecutionUntil(until)
	require.NoError(t, err)
	return f.manager.AwaitExecution(context.Background(), f.client, *f.pipeline, execution, cm.AwaitOptions{Until: parsed, Timeout: timeout})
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

func runAndAwait(t *testing.T, until string, timeout time.Duration, polled ...string) (*cm.Execution, error) {
	t.Helper()
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath:          idle(),
		"PUT " + cmExecutionPath:          started(),
		"GET " + cmExecutionPath + "/500": executionReplies(polled...),
	})
	run, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyFail})
	require.NoError(t, err)
	require.True(t, run.Started)
	return f.await(t, *run.Execution, until, timeout)
}

func exitStatus(err error) string {
	var statusErr cm.ExitStatusError
	if errors.As(err, &statusErr) {
		return statusErr.ExitStatus()
	}
	return ""
}

func TestCloudManagerNavigation(t *testing.T) {
	t.Parallel()
	fake := newFakeCloudManager(t, nil)
	manager := fake.aem(t).CloudManager()

	programs, err := manager.Programs(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{"Acme", "Acme Sandbox"}, []string{programs[0].Name, programs[1].Name}, "pages are followed, and the 'next' link of the last page is not")

	request := fake.firstRequest()
	assert.Equal(t, "Bearer "+cmToken(t), request.Header.Get("Authorization"))
	assert.Equal(t, "test-client", request.Header.Get("x-api-key"))
	assert.Equal(t, "ORG@AdobeOrg", request.Header.Get("x-gw-ims-org-id"))

	_, environment, err := manager.FindEnvironment(context.Background(), "", "")
	require.NoError(t, err)
	assert.Equal(t, "hibernated", environment.Status)

	_, program, byID, err := manager.FindPipeline(context.Background(), "1", "11")
	require.NoError(t, err)
	assert.Equal(t, "Prod Deploy", byID.Name)
	assert.Equal(t, "main", byID.Ref())
	assert.Equal(t, "acme-ims", program.IMSTenantID, "the tenant is kept for the web addresses")

	_, _, _, err = manager.FindPipeline(context.Background(), "", "Feature")
	assert.ErrorContains(t, err, "pipeline name 'Feature' is ambiguous")
	_, _, _, err = manager.FindPipeline(context.Background(), "", "Missing")
	assert.ErrorContains(t, err, "Dev Deploy (10)")
	_, _, err = manager.FindProgram(context.Background(), "Other")
	assert.ErrorContains(t, err, "program 'Other' not found")
}

func TestCloudManagerIdentityAndURL(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, nil)
	assert.Equal(t, cmIdentity, f.manager.Identity())
	assert.Equal(t, "https://experience.adobe.com/#/@acme-ims/cloud-manager/pipelineexecution.html/program/1/pipeline/10/execution/500",
		f.manager.ExecutionURL(*f.program, cm.Execution{ID: "500", ProgramID: "1", PipelineID: "10"}))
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
	assert.Equal(t, cm.ExitStatusFailed, exitStatus(err))
	assert.ErrorContains(t, err, "step 'deploy:dev' is 'FAILED'")
}

func TestCloudManagerAwaitCancelled(t *testing.T) {
	t.Parallel()
	_, err := runAndAwait(t, "finished", time.Minute, "cancelled")
	assert.Equal(t, cm.ExitStatusCancelled, exitStatus(err))
}

func TestCloudManagerAwaitTimeout(t *testing.T) {
	t.Parallel()
	execution, err := runAndAwait(t, "finished", 20*time.Millisecond, "building")
	assert.Equal(t, cm.ExitStatusTimeout, exitStatus(err))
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
	assert.Equal(t, cm.ExitStatusFailed, exitStatus(err), "an execution ending without the step fails the wait")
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

	execution, err := f.await(t, cm.Execution{ID: "500", Status: "RUNNING"}, "finished", time.Minute)
	require.NoError(t, err, "outages of the API while awaiting are waited out")
	assert.Equal(t, "FINISHED", execution.Status)
}

func TestCloudManagerAwaitStopsOnLastingFailure(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath + "/404": {{status: http.StatusNotFound, body: `{"title":"Execution not found"}`}}})

	started := time.Now()
	_, err := f.await(t, cm.Execution{ID: "404", Status: "RUNNING"}, "finished", 30*time.Second)
	assert.ErrorContains(t, err, "Execution not found")
	assert.Less(t, time.Since(started), 10*time.Second, "a failure that repeats ends the wait at once, not at the timeout")
}

func TestCloudManagerAwaitTimeoutTellsLastFailure(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath + "/500": {{status: http.StatusBadGateway}}})

	_, err := f.await(t, cm.Execution{ID: "500", Status: "RUNNING"}, "finished", 30*time.Millisecond)
	assert.Equal(t, cm.ExitStatusTimeout, exitStatus(err))
	assert.ErrorContains(t, err, "502")
}

func TestCloudManagerAwaitInterrupted(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath + "/500": executionReplies("building")})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	_, err := f.manager.AwaitExecution(ctx, f.client, *f.pipeline, cm.Execution{ID: "500"}, cm.AwaitOptions{Until: cm.ExecutionUntil{Mode: cm.UntilFinished}, Timeout: time.Hour})
	assert.ErrorContains(t, err, "keeps running in Cloud Manager, follow it again with 'aem cloudmanager execution await --execution 500'")
}

func TestCloudManagerAwaitStart(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: {{status: http.StatusNotFound}, {status: http.StatusNotFound}, {file: "execution/building-other"}}})

	execution, err := f.manager.AwaitStart(context.Background(), f.client, *f.pipeline, time.Minute)
	require.NoError(t, err)
	assert.Equal(t, "ON_COMMIT", execution.Trigger)

	idleFixture := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: idle()})
	_, err = idleFixture.manager.AwaitStart(context.Background(), idleFixture.client, *idleFixture.pipeline, 20*time.Millisecond)
	assert.Equal(t, cm.ExitStatusTimeout, exitStatus(err))
}

func TestCloudManagerRunBusy(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: executionReplies("building")})

	_, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyFail})
	assert.Equal(t, cm.ExitStatusBusy, exitStatus(err))
	assert.ErrorContains(t, err, "execution '500' (RUNNING)")

	run, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyAttach})
	require.NoError(t, err)
	assert.False(t, run.Started)
	assert.Equal(t, "500", run.Execution.ID)
	assert.Zero(t, f.fake.count("PUT "+cmExecutionPath))
}

func TestCloudManagerRunAttachOwn(t *testing.T) {
	t.Parallel()
	own := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: executionReplies("building")})
	run, err := own.run(cm.RunOptions{IfBusy: cm.IfBusyAttachOwn})
	require.NoError(t, err, "a repeated job follows what its credentials started")
	assert.False(t, run.Started)

	_, err = own.run(cm.RunOptions{IfBusy: cm.IfBusyAttachOwn, Ref: "release/1.2"})
	assert.Equal(t, cm.ExitStatusBusy, exitStatus(err))
	assert.ErrorContains(t, err, "it builds 'main', not 'release/1.2'")

	other := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: executionReplies("building-other")})
	_, err = other.run(cm.RunOptions{IfBusy: cm.IfBusyAttachOwn})
	assert.Equal(t, cm.ExitStatusBusy, exitStatus(err))
	assert.ErrorContains(t, err, "started by 'ON_COMMIT', not by these credentials")
	assert.Zero(t, other.fake.count("PUT "+cmExecutionPath))
}

func TestCloudManagerRunWaitsUntilFree(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		// the running execution ends, another one started meanwhile ends too, then the pipeline is free
		"GET " + cmExecutionPath:          append(executionReplies("building-colleague", "building-other"), idle()...),
		"GET " + cmExecutionPath + "/500": executionReplies("building-colleague", "finished", "cancelled"),
		"PUT " + cmExecutionPath:          started(),
	})
	run, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyWait})
	require.NoError(t, err)
	assert.True(t, run.Started, "started once the pipeline is free")
	assert.Equal(t, 3, f.fake.count("GET "+cmExecutionPath+"/500"), "each running execution is awaited until it has ended")
	assert.Equal(t, 1, f.fake.count("PUT "+cmExecutionPath))

	busy := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath:          executionReplies("building-colleague"),
		"GET " + cmExecutionPath + "/500": executionReplies("building-colleague"),
	})
	_, err = busy.run(cm.RunOptions{IfBusy: cm.IfBusyWait, BusyTimeout: 50 * time.Millisecond})
	assert.Equal(t, cm.ExitStatusTimeout, exitStatus(err))
	assert.ErrorContains(t, err, "did not become free")
	assert.Zero(t, busy.fake.count("PUT "+cmExecutionPath), "nothing is started while the pipeline stays busy")
}

func TestCloudManagerRunWaitReadsRefAgain(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath:          append(executionReplies("building-colleague"), idle()...),
		"GET " + cmExecutionPath + "/500": executionReplies("finished"),
		"PUT " + cmExecutionPath:          started(),
	})
	// while the pipeline was awaited, its ref became 'release/1.2' (fixture of the pipeline itself)
	run, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyWait, Ref: "release/1.2"})
	require.NoError(t, err)
	assert.True(t, run.Started)
	assert.Empty(t, run.PreviousRef, "the ref as it is after waiting, not as it was before")
	assert.Zero(t, f.fake.count("PATCH "+cmPipelinePath))
}

func TestCloudManagerRunBusyOnStart(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath: {{status: http.StatusNotFound}, {file: "execution/building-other"}},
		"PUT " + cmExecutionPath: {{status: http.StatusPreconditionFailed}},
	})
	_, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyAttachOwn})
	assert.Equal(t, cm.ExitStatusBusy, exitStatus(err), "another start in the meantime is not taken as this run's")
	assert.ErrorContains(t, err, "not by these credentials")
}

// Cloud Manager refuses a start also when no execution runs, e.g. while the pipeline's environment is updating:
// its reason is told instead of the advice for a pipeline busy with another execution.
func TestCloudManagerRunStartRefusedWithoutExecution(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath: idle(),
		"PUT " + cmExecutionPath: {{status: http.StatusPreconditionFailed, body: `{"type":"http://ns.adobe.com/adobecloud/cannot-start-execution","status":412,"title":"Cannot start execution",` +
			`"errors":[{"code":"CANNOT_START_EXECUTION_ENVIRONMENT_INVALID_STATE","message":"Cannot start execution: programId=1, pipelineId=11, environmentId=21, reason='The environment is in an invalid state, status=UPDATING.'"}]}`}},
	})
	_, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyFail})
	assert.Equal(t, cm.ExitStatusBusy, exitStatus(err), "worth a retry later")
	assert.ErrorContains(t, err, "status=UPDATING")
	assert.NotContains(t, err.Error(), "--if-busy", "no execution runs to wait for or follow")
}

func TestCloudManagerRunRetriesRefusedStart(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"GET " + cmExecutionPath: idle(),
		"PUT " + cmExecutionPath: {{status: http.StatusServiceUnavailable, retryAfter: "0", body: `{"title":"Cloud Manager is in maintenance"}`}, {status: http.StatusTooManyRequests}, {status: http.StatusCreated, file: "execution/not-started"}},
	})
	run, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyFail})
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
			run, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyFail})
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
	_, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyFail})
	assert.ErrorContains(t, err, "cannot tell whether pipeline 'Dev Deploy' started")
}

func TestCloudManagerRunWithRef(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"PATCH " + cmPipelinePath: {{file: "program/1/pipeline/10"}},
		"PUT " + cmExecutionPath:  {{status: http.StatusBadRequest, body: `{"title":"Pipeline execution failed","status":400}`}},
	})
	run, err := f.run(cm.RunOptions{Ref: "release/1.2", IfBusy: cm.IfBusyFail})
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
			run, err := f.run(cm.RunOptions{Ref: "release/1.2", IfBusy: cm.IfBusyAttachOwn, RefRestore: cm.RefRestorePrevious})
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
	run, err := f.run(cm.RunOptions{Ref: "release/1.2", IfBusy: cm.IfBusyFail, RefRestore: cm.RefRestorePrevious})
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
	guard := f.manager.NewRefGuard(context.Background(), f.client, *f.pipeline, "release/1.2", "main")
	execution, err := f.manager.AwaitExecution(context.Background(), f.client, *f.pipeline, cm.Execution{ID: "500"}, cm.AwaitOptions{
		Until: cm.ExecutionUntil{Mode: cm.UntilFinished}, Timeout: time.Minute, Watch: guard.Watch,
	})
	require.NoError(t, err)
	guard.Finish(execution)
	assert.True(t, guard.Restored())
	patches := f.fake.bodiesOf("PATCH " + cmPipelinePath)
	require.Len(t, patches, 1, "the ref is restored once, after the execution ended, as Cloud Manager refuses changes to a running pipeline")
	assert.Contains(t, patches[0], `"branch":"main"`)
}

func TestCloudManagerRefGuardMismatch(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath + "/500": executionReplies("building")})
	guard := f.manager.NewRefGuard(context.Background(), f.client, *f.pipeline, "release/1.2", "")
	_, err := f.manager.AwaitExecution(context.Background(), f.client, *f.pipeline, cm.Execution{ID: "500"}, cm.AwaitOptions{
		Until: cm.ExecutionUntil{Mode: cm.UntilFinished}, Timeout: time.Minute, Watch: guard.Watch,
	})
	assert.Equal(t, cm.ExitStatusFailed, exitStatus(err))
	assert.ErrorContains(t, err, "builds 'main' instead of the requested 'release/1.2'")
}

func TestCloudManagerRefGuardMismatchKeepsOthersChange(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"PATCH " + cmPipelinePath:         {{file: "program/1/pipeline/10"}},
		"GET " + cmExecutionPath + "/500": executionReplies("building-release"),
	})
	guard := f.manager.NewRefGuard(context.Background(), f.client, *f.pipeline, "feature", "main")
	execution, err := f.manager.AwaitExecution(context.Background(), f.client, *f.pipeline, cm.Execution{ID: "500"}, cm.AwaitOptions{
		Until: cm.ExecutionUntil{Mode: cm.UntilFinished}, Timeout: time.Minute, Watch: guard.Watch,
	})
	guard.Finish(execution)
	assert.Equal(t, cm.ExitStatusFailed, exitStatus(err))
	assert.False(t, guard.Restored())
	assert.Zero(t, f.fake.count("PATCH "+cmPipelinePath), "someone else set the ref meanwhile; restoring would undo it")
}

func TestCloudManagerRefGuardNotRestoredWhileRunning(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"PATCH " + cmPipelinePath:         {{file: "program/1/pipeline/10"}},
		"GET " + cmExecutionPath + "/500": executionReplies("building-release", "deploying-release", "deploying-release"),
	})
	guard := f.manager.NewRefGuard(context.Background(), f.client, *f.pipeline, "release/1.2", "main")
	execution, err := f.manager.AwaitExecution(context.Background(), f.client, *f.pipeline, cm.Execution{ID: "500"}, cm.AwaitOptions{
		Until: cm.ExecutionUntil{Mode: cm.UntilStepFinished, Step: cm.StepSelector{Action: "build"}}, Timeout: time.Minute, Watch: guard.Watch,
	})
	require.NoError(t, err)
	guard.Finish(execution)
	assert.False(t, guard.Restored(), "Cloud Manager refuses changes to a pipeline while its execution runs, even after the build")
	assert.NoError(t, guard.Err(), "the execution still runs, so the ref is restored later, not failed")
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
	assert.Equal(t, cm.ExitStatusTimeout, exitStatus(err))
	assert.Equal(t, "hibernated", environment.Status)
}

func TestCloudManagerAwaitEnvironmentSurvivesPassingFailures(t *testing.T) {
	t.Parallel()
	unavailable := cmReply{status: http.StatusServiceUnavailable}
	fake := newFakeCloudManager(t, map[string][]cmReply{
		"GET /api/program/1/environments": {unavailable, unavailable, unavailable, unavailable, {file: "program/1/environments"}},
	})
	_, err := fake.aem(t).CloudManager().AwaitEnvironment(context.Background(), "", "", 300*time.Millisecond)
	assert.Equal(t, cm.ExitStatusTimeout, exitStatus(err), "a failure before the first read is waited out too")
	assert.Greater(t, fake.count("GET /api/program/1/environments"), 4)

	_, err = fake.aem(t).CloudManager().AwaitEnvironment(context.Background(), "", "missing", time.Minute)
	assert.ErrorContains(t, err, "missing", "an environment that does not exist is not waited for")
	assert.NotEqual(t, cm.ExitStatusTimeout, exitStatus(err))
}

func TestParseExecutionUntil(t *testing.T) {
	t.Parallel()
	valid := map[string]cm.ExecutionUntil{
		"finished":                          {Mode: cm.UntilFinished},
		"waiting":                           {Mode: cm.UntilWaiting},
		"step=approval":                     {Mode: cm.UntilStep, Step: cm.StepSelector{Action: "approval"}},
		"step-finished=deploy:stage":        {Mode: cm.UntilStepFinished, Step: cm.StepSelector{Action: "deploy", EnvironmentType: "stage"}},
		"deploy-command=detach:dispatcher1": {Mode: cm.UntilDeployCommand, CommandType: "detach", CommandInstance: "dispatcher1"},
	}
	for value, expected := range valid {
		until, err := cm.ParseExecutionUntil(value)
		require.NoError(t, err, value)
		assert.Equal(t, expected, until)
		assert.Equal(t, value, until.String())
	}
	for _, value := range []string{"", "done", "finished=x", "step=", "step=:stage", "deploy-command=detach", "deploy-command=:x"} {
		_, err := cm.ParseExecutionUntil(value)
		assert.Error(t, err, value)
	}
}

func inMemoryExecution(status string, steps ...cm.StepState) cm.Execution {
	execution := cm.Execution{ID: "500", Status: status}
	execution.Embedded.StepStates = steps
	return execution
}

func endedExecution() cm.Execution {
	return inMemoryExecution("FINISHED", cm.StepState{Action: "build", Status: "FINISHED", Branch: "release/1.2"})
}

func TestCloudManagerRefGuardRestoresAfterInterruption(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"PATCH " + cmPipelinePath: {{file: "program/1/pipeline/10"}}})
	ctx, cancel := context.WithCancel(context.Background())
	guard := f.manager.NewRefGuard(ctx, f.client, *f.pipeline, "release/1.2", "main")
	cancel() // the CI job was cancelled
	execution := endedExecution()
	guard.Finish(&execution)
	assert.True(t, guard.Restored(), "an interruption must not leave the pipeline at the temporary ref")
}

func TestCloudManagerRefGuardFinishReadsAgain(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"PATCH " + cmPipelinePath:         {{file: "program/1/pipeline/10"}},
		"GET " + cmExecutionPath + "/500": executionReplies("finished"),
	})
	guard := f.manager.NewRefGuard(context.Background(), f.client, *f.pipeline, "release/1.2", "main")
	lastRead := inMemoryExecution("RUNNING", cm.StepState{Action: "build", Status: "RUNNING"})
	guard.Finish(&lastRead)
	assert.True(t, guard.Restored(), "the execution may have ended since the last read")
}

func TestCloudManagerRefGuardRetriesFailedRestore(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"PATCH " + cmPipelinePath: {{status: http.StatusConflict}, {file: "program/1/pipeline/10"}}})
	guard := f.manager.NewRefGuard(context.Background(), f.client, *f.pipeline, "release/1.2", "main")
	execution := endedExecution()
	require.NoError(t, guard.Watch(execution))
	assert.False(t, guard.Restored())
	guard.Finish(&execution)
	assert.True(t, guard.Restored(), "one failed attempt is not the last")
	assert.Equal(t, 2, f.fake.count("PATCH "+cmPipelinePath))
}

func TestCloudManagerRefGuardKeepsChangeMeanwhile(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmPipelinePath: {{file: "program/1/pipeline/10-changed"}}})
	guard := f.manager.NewRefGuard(context.Background(), f.client, *f.pipeline, "release/1.2", "main")
	execution := endedExecution()
	require.NoError(t, guard.Watch(execution))
	guard.Finish(&execution)
	assert.False(t, guard.Restored())
	assert.Zero(t, f.fake.count("PATCH "+cmPipelinePath), "the pipeline was repointed during the build; restoring would undo that")
	assert.NoError(t, guard.Err())
}

func TestCloudManagerRefGuardLeavesRefToNewerExecution(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{
		"PATCH " + cmPipelinePath: {{status: http.StatusBadRequest, body: `{"title":"Cannot update pipeline","status":400}`}},
		"GET " + cmExecutionPath:  executionReplies("building-next"),
	})
	guard := f.manager.NewRefGuard(context.Background(), f.client, *f.pipeline, "release/1.2", "main")
	execution := endedExecution()
	require.NoError(t, guard.Watch(execution))
	guard.Finish(&execution)
	assert.False(t, guard.Restored())
	assert.NoError(t, guard.Err(), "a newer execution holds the pipeline; it restores the ref itself when asked to, so the deployment succeeded")
}

func TestCloudManagerRefGuardRestoreFailureIsError(t *testing.T) {
	t.Parallel()
	for name, refused := range map[string]cmReply{
		"forbidden":            {status: http.StatusForbidden},
		"locked, nothing runs": {status: http.StatusBadRequest, body: `{"title":"Cannot update pipeline","status":400}`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newCMFixture(t, map[string][]cmReply{"PATCH " + cmPipelinePath: {refused}, "GET " + cmExecutionPath: idle()})
			guard := f.manager.NewRefGuard(context.Background(), f.client, *f.pipeline, "release/1.2", "main")
			execution := endedExecution()
			require.NoError(t, guard.Watch(execution))
			guard.Finish(&execution)
			var restoreErr *cm.RefRestoreError
			require.ErrorAs(t, guard.Err(), &restoreErr)
			assert.Empty(t, exitStatus(guard.Err()), "status 'error', exit code 1")
			assert.ErrorContains(t, guard.Err(), "still builds 'release/1.2': cannot restore ref 'main'")
		})
	}
}

func TestCloudManagerRunRestoreTarget(t *testing.T) {
	t.Parallel()
	replies := func() map[string][]cmReply {
		return map[string][]cmReply{"GET " + cmExecutionPath: {{file: "execution/building-release"}}}
	}
	run, err := newCMFixture(t, replies()).run(cm.RunOptions{Ref: "release/1.2", IfBusy: cm.IfBusyAttachOwn, RefRestore: "main"})
	require.NoError(t, err)
	assert.Equal(t, "main", run.RestoreRef, "a retried job that attaches still knows where to restore when told")

	run, err = newCMFixture(t, replies()).run(cm.RunOptions{Ref: "release/1.2", IfBusy: cm.IfBusyAttachOwn, RefRestore: cm.RefRestorePrevious})
	require.NoError(t, err)
	assert.Empty(t, run.RestoreRef, "an attached run did not change the ref, so it does not know the previous one")
}

func TestCloudManagerRunRefNeedsBuild(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, map[string][]cmReply{"GET " + cmExecutionPath: idle()})
	pipeline := *f.pipeline
	pipeline.Phases = lo.Filter(pipeline.Phases, func(phase cm.PipelinePhase, _ int) bool { return phase.Type != cm.PhaseBuild })
	_, err := f.manager.RunPipeline(context.Background(), f.client, pipeline, cm.RunOptions{Ref: "release/1.2", IfBusy: cm.IfBusyFail})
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
	run, err := f.run(cm.RunOptions{IfBusy: cm.IfBusyFail})
	require.NoError(t, err, "an answer naming no execution is treated as lost, and the running one is read instead")
	assert.Equal(t, "500", run.Execution.ID)
	assert.Equal(t, 1, f.fake.count("PUT "+cmExecutionPath))
}

func TestCloudManagerAwaitCancelledByStep(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, nil)
	for name, execution := range map[string]cm.Execution{
		"step first":      inMemoryExecution("RUNNING", cm.StepState{Action: "deploy", EnvironmentType: "prod", Status: "CANCELLED"}),
		"execution first": inMemoryExecution("CANCELLING", cm.StepState{Action: "deploy", EnvironmentType: "prod", Status: "FAILED"}),
	} {
		_, err := f.await(t, execution, "step-finished=deploy:prod", time.Minute)
		assert.Equal(t, cm.ExitStatusCancelled, exitStatus(err), "%s: a cancellation is told as such whichever status the read caught first", name)
	}
}

func TestCloudManagerAwaitStepPassedBefore(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, nil)
	approved := inMemoryExecution("RUNNING", cm.StepState{Action: "approval", EnvironmentType: "prod", Status: "FINISHED"})
	_, err := f.await(t, approved, "step=approval:prod", time.Minute)
	assert.NoError(t, err, "a retried job awaiting an approval already given goes on")
}

func TestCloudManagerAwaitStopsOnTokenFailure(t *testing.T) {
	t.Parallel()
	fake := newFakeCloudManager(t, map[string][]cmReply{"POST /ims/token/v3": {{status: http.StatusUnauthorized, body: `{"error":"invalid_client"}`}}})
	aem := fake.aem(t)
	v := aem.Config().Values()
	v.Set("cm.credentials", map[string]any{"type": "oauth", "client_id": "wrong", "client_secret": "wrong", "org_id": "ORG@AdobeOrg"})
	v.Set("cm.ims.endpoint", fake.server.URL)
	client, err := aem.CloudManager().Client()
	require.NoError(t, err)
	started := time.Now()
	_, err = aem.CloudManager().AwaitExecution(context.Background(), client, cm.Pipeline{Links: cm.Links{"http://ns.adobe.com/adobecloud/rel/execution/id": {Href: cmExecutionPath + "/{executionId}", Templated: true}}},
		inMemoryExecution("RUNNING"), cm.AwaitOptions{Until: cm.ExecutionUntil{Mode: cm.UntilFinished}, Timeout: 30 * time.Second})
	assert.ErrorIs(t, err, cm.ErrToken)
	assert.NotEqual(t, cm.ExitStatusTimeout, exitStatus(err), "credentials that are refused will not pass")
	assert.Less(t, time.Since(started), 10*time.Second)
}

func TestCloudManagerCredentialsFromEnvironment(t *testing.T) {
	// no t.Parallel: it sets environment variables
	fake := newFakeCloudManager(t, nil)
	aem := fake.aem(t)
	v := aem.Config().Values()
	v.Set("cm.credentials", nil)
	for _, name := range []string{"AEM_CM_CLIENT_ID", "AEM_CM_CLIENT_SECRET", "AEM_CM_ORG_ID"} {
		t.Setenv(name, "")
	}
	_, err := aem.CloudManager().Client()
	assert.ErrorContains(t, err, "set 'cm.credentials' or the variables AEM_CM_CLIENT_ID, AEM_CM_CLIENT_SECRET, AEM_CM_ORG_ID")

	t.Setenv("AEM_CM_CLIENT_ID", "client")
	_, err = aem.CloudManager().Client()
	assert.ErrorContains(t, err, "client_secret", "a partial set of variables names what is missing")

	t.Setenv("AEM_CM_CLIENT_SECRET", "secret")
	t.Setenv("AEM_CM_ORG_ID", "ORG@AdobeOrg")
	_, err = aem.CloudManager().Client()
	assert.NoError(t, err, "a CI job or an ad hoc call needs no aem.yml")
}

func TestCloudManagerPagingEndsOnRepeatedPage(t *testing.T) {
	t.Parallel()
	fake := newFakeCloudManager(t, map[string][]cmReply{"GET /api/tenants": {{status: http.StatusOK, body: `{"_embedded":{"tenants":[{"id":"acme","_links":{"http://ns.adobe.com/adobecloud/rel/programs":{"href":"/api/tenant/acme/programs"}}}]},"_links":{"next":{"href":"/api/tenants"}}}`}}})
	programs, err := fake.aem(t).CloudManager().Programs(context.Background())
	require.NoError(t, err)
	assert.NotEmpty(t, programs)
	assert.Equal(t, 1, fake.count("GET /api/tenants"), "a page read before ends the paging")
}
