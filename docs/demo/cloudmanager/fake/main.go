// Command fake serves a small, synthetic Cloud Manager API for recording the Cloud Manager demos (see '../record.sh'):
// program 'Acme' with the pipelines 'Dev Deploy' and 'Prod Deploy'. Executions advance one step on every read, so a
// whole release plays in seconds; 'Prod Deploy' starts busy with someone else's execution, and a build of the ref
// 'feature/broken' fails with a log to show. The pipelines build repository 'acme-site', served over HTTPS by
// 'git http-backend' with basic authentication, so code can be published to it. It speaks the wire format AEM Compose
// reads, nothing more.
package main

import (
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	rel          = "http://ns.adobe.com/adobecloud/rel/"
	brokenRef    = "feature/broken"
	ourUser      = "release-bot@techacct.adobe.com"
	someoneElse  = "nightly-tests@techacct.adobe.com"
	runningLong  = 1 << 30
	timeLayout   = "2006-01-02T15:04:05.000-0700"
	logPathStart = "/files/log/"
	repoPath     = "acme/acme-site"
)

// stage is a step of a pipeline; reads is how many reads it stays running.
type stage struct {
	action, environmentType string
	reads                   int
}

type pipeline struct {
	id, name, ref string
	stages        []stage
	current       *execution
	executions    []*execution
}

type step struct {
	stage
	status   string
	read     int
	approved bool
}

type execution struct {
	id       string
	pipeline *pipeline
	branch   string
	commit   string
	user     string
	status   string
	created  time.Time
	steps    []*step
}

// minutes is how long a step of the action lasts in the times the fake reports, so a summary reads like a real one.
var minutes = map[string]int{"validate": 1, "build": 9, "codeQuality": 4, "buildImage": 6, "deploy": 12}

type fake struct {
	mu        sync.Mutex
	pipelines []*pipeline
	nextID    int
	gitRoot   string
	gitURL    string
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8999", "Address to listen on")
	gitRoot := flag.String("git-root", "", "Directory to keep the git repository in")
	caFile := flag.String("ca-file", "", "File to write the certificate of the git server to, for GIT_SSL_CAINFO")
	flag.Parse()
	f := &fake{nextID: 4201, gitRoot: *gitRoot, pipelines: []*pipeline{
		{id: "10", name: "Dev Deploy", ref: "main", stages: []stage{
			{"validate", "", 1}, {"build", "", 3}, {"codeQuality", "", 1}, {"buildImage", "", 2}, {"deploy", "dev", 3},
		}},
		{id: "11", name: "Prod Deploy", ref: "main", stages: []stage{
			{"validate", "", 1}, {"build", "", 2}, {"codeQuality", "", 1}, {"buildImage", "", 1}, {"deploy", "stage", 2},
			{"approval", "prod", 0}, {"deploy", "prod", 3},
		}},
	}}
	// Someone else's execution keeps 'Prod Deploy' busy until it is cancelled
	busy := f.start(f.pipelines[1], someoneElse)
	busy.status = "RUNNING"
	busy.steps[0].status = "FINISHED"
	busy.steps[1].status = "RUNNING"
	busy.steps[1].reads = runningLong
	if *gitRoot != "" {
		f.gitURL = serveGit(*gitRoot, *caFile)
	}
	log.Printf("fake Cloud Manager listening on http://%s/api/tenants", *addr)
	log.Fatal(http.ListenAndServe(*addr, f))
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.HasPrefix(r.URL.Path, logPathStart) {
		serveLog(w, strings.TrimPrefix(r.URL.Path, logPathStart))
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/"), "/"), "/")
	route := r.Method + " " + strings.Join(parts, "/")
	switch {
	case route == "GET tenants":
		reply(w, http.StatusOK, list("tenants", map[string]any{"id": "acme", "imsOrgId": "ACME@AdobeOrg", "imsTenantId": "acme",
			"_links": links("tenant/acme", map[string]string{"programs": "tenant/acme/programs"})}))
	case route == "GET tenant/acme/programs":
		reply(w, http.StatusOK, list("programs", program(false)))
	case route == "GET program/1":
		reply(w, http.StatusOK, program(true))
	case route == "GET program/1/pipelines":
		items := make([]any, len(f.pipelines))
		for i, p := range f.pipelines {
			items[i] = p.json()
		}
		reply(w, http.StatusOK, list("pipelines", items...))
	case route == "GET program/1/repositories":
		reply(w, http.StatusOK, list("repositories", map[string]any{"id": "7", "programId": "1", "repo": "acme-site", "type": "standard",
			"repositoryUrl": f.gitURL, "_links": links("program/1/repository/7", nil)}))
	case route == "GET program/1/environments":
		reply(w, http.StatusOK, list("environments", environment("100", "acme-dev", "dev"), environment("101", "acme-stage", "stage"), environment("102", "acme-prod", "prod")))
	case len(parts) >= 4 && parts[0] == "program" && parts[2] == "pipeline":
		p := f.pipeline(parts[3])
		if p == nil {
			reply(w, http.StatusNotFound, map[string]any{"title": "pipeline not found"})
			return
		}
		f.servePipeline(w, r, p, parts[4:])
	default:
		reply(w, http.StatusNotFound, map[string]any{"title": "not found"})
	}
}

func (f *fake) servePipeline(w http.ResponseWriter, r *http.Request, p *pipeline, rest []string) {
	switch {
	case len(rest) == 0 && r.Method == http.MethodGet:
		reply(w, http.StatusOK, p.json())
	case len(rest) == 0 && r.Method == http.MethodPatch:
		var body struct {
			Phases []struct {
				Branch string `json:"branch"`
			} `json:"phases"`
		}
		if json.NewDecoder(r.Body).Decode(&body) == nil && len(body.Phases) > 0 {
			p.ref = body.Phases[0].Branch
		}
		reply(w, http.StatusOK, p.json())
	case len(rest) == 1 && rest[0] == "execution" && r.Method == http.MethodGet:
		if p.current == nil {
			reply(w, http.StatusNotFound, map[string]any{"title": "pipeline is idle"})
			return
		}
		reply(w, http.StatusOK, p.current.json())
	case len(rest) == 1 && rest[0] == "execution" && r.Method == http.MethodPut:
		if p.current != nil {
			reply(w, http.StatusPreconditionFailed, map[string]any{"title": "pipeline is busy"})
			return
		}
		reply(w, http.StatusCreated, f.start(p, ourUser).json())
	case len(rest) == 1 && rest[0] == "executions":
		items := make([]any, len(p.executions))
		for i, e := range p.executions {
			items[len(items)-1-i] = e.json()
		}
		reply(w, http.StatusOK, list("executions", items...))
	case len(rest) == 2 && rest[0] == "execution" && r.Method == http.MethodGet:
		e := p.execution(rest[1])
		if e == nil {
			reply(w, http.StatusNotFound, map[string]any{"title": "execution not found"})
			return
		}
		e.tick()
		reply(w, http.StatusOK, e.json())
	case len(rest) == 7 && rest[0] == "execution" && r.Method == http.MethodGet && rest[6] == "logs":
		e := p.execution(rest[1])
		if e == nil {
			reply(w, http.StatusNotFound, map[string]any{"title": "execution not found"})
			return
		}
		reply(w, http.StatusOK, map[string]any{"redirect": fmt.Sprintf("http://%s%s%s-%s.log?signature=synthetic", r.Host, logPathStart, e.id, rest[5])})
	case len(rest) == 7 && rest[0] == "execution" && r.Method == http.MethodPut:
		e := p.execution(rest[1])
		if e == nil || !e.decide(rest[5], rest[6]) {
			reply(w, http.StatusBadRequest, map[string]any{"title": "step takes no such decision"})
			return
		}
		w.WriteHeader(http.StatusAccepted)
	default:
		reply(w, http.StatusNotFound, map[string]any{"title": "not found"})
	}
}

func (f *fake) pipeline(id string) *pipeline {
	for _, p := range f.pipelines {
		if p.id == id {
			return p
		}
	}
	return nil
}

func (f *fake) start(p *pipeline, user string) *execution {
	e := &execution{id: fmt.Sprint(f.nextID), pipeline: p, branch: p.ref, commit: f.tip(p.ref), user: user, status: "NOT_STARTED", created: time.Now().UTC().Add(-time.Hour)}
	f.nextID++
	for _, s := range p.stages {
		e.steps = append(e.steps, &step{stage: s, status: "NOT_STARTED"})
	}
	p.current = e
	p.executions = append(p.executions, e)
	return e
}

func (p *pipeline) execution(id string) *execution {
	for _, e := range p.executions {
		if e.id == id {
			return e
		}
	}
	return nil
}

// tick moves the execution one read further: the running step runs on, finishes, fails, or waits for its approval.
func (e *execution) tick() {
	if e.ended() {
		return
	}
	e.status = "RUNNING"
	for _, s := range e.steps {
		switch {
		case s.status == "FINISHED":
			continue
		case s.action == "approval" && s.approved:
			s.status = "FINISHED"
			continue
		case s.action == "approval":
			s.status = "WAITING"
			return
		case s.status == "NOT_STARTED":
			s.status = "RUNNING"
			return
		case s.read+1 < s.reads:
			s.read++
			return
		case s.action == "build" && e.branch == brokenRef:
			s.status = "FAILED"
			e.end("FAILED")
			return
		default:
			s.status = "FINISHED"
			continue
		}
	}
	e.end("FINISHED")
}

func (e *execution) ended() bool {
	return e.status == "FINISHED" || e.status == "FAILED" || e.status == "CANCELLED"
}

func (e *execution) end(status string) {
	e.status = status
	e.pipeline.current = nil
}

// decide takes a decision on a step: 'advance' approves a waiting approval, 'cancel' stops a running step.
func (e *execution) decide(stepID, decision string) bool {
	for i, s := range e.steps {
		if fmt.Sprint(i+1) != stepID {
			continue
		}
		switch {
		case decision == "advance" && s.action == "approval" && s.status == "WAITING":
			s.approved = true
			return true
		case decision == "cancel" && (s.status == "RUNNING" || s.status == "WAITING"):
			s.status = "CANCELLED"
			e.end("CANCELLED")
			return true
		}
	}
	return false
}

func (p *pipeline) json() map[string]any {
	base := "program/1/pipeline/" + p.id
	phases := []map[string]any{{"name": "VALIDATE", "type": "VALIDATE"}, {"name": "BUILD_1", "type": "BUILD", "repositoryId": "7", "branch": p.ref}}
	return map[string]any{"id": p.id, "programId": "1", "name": p.name, "trigger": "MANUAL", "status": map[bool]string{true: "BUSY", false: "IDLE"}[p.current != nil],
		"phases": phases, "_links": links(base, map[string]string{"execution": base + "/execution", "executions": base + "/executions"}, "execution/id", "/api/"+base+"/execution/{executionId}")}
}

func (e *execution) json() map[string]any {
	base := "program/1/pipeline/" + e.pipeline.id + "/execution/" + e.id
	steps := make([]any, len(e.steps))
	at := e.created
	for i, s := range e.steps {
		stepBase := fmt.Sprintf("%s/phase/p/step/%d", base, i+1)
		related := map[string]string{}
		switch s.status {
		case "WAITING":
			related["pipeline/advance"] = stepBase + "/advance"
			related["pipeline/cancel"] = stepBase + "/cancel"
		case "RUNNING":
			related["pipeline/cancel"] = stepBase + "/cancel"
		}
		if s.status != "NOT_STARTED" && s.action != "approval" {
			related["pipeline/logs"] = stepBase + "/logs"
		}
		item := map[string]any{"id": fmt.Sprint(i + 1), "stepId": fmt.Sprint(i + 1), "phaseId": "p", "action": s.action, "status": s.status, "_links": links(stepBase, related)}
		if s.environmentType != "" {
			item["environmentType"] = s.environmentType
			item["environment"] = "acme-" + s.environmentType
		}
		if s.action == "build" && s.status != "NOT_STARTED" {
			item["branch"] = e.branch
			if e.commit != "" {
				item["commitId"] = e.commit
			}
		}
		if s.status != "NOT_STARTED" {
			item["startedAt"] = at.Format(timeLayout)
			at = at.Add(time.Duration(minutes[s.action])*time.Minute + 17*time.Second)
			if s.status != "RUNNING" && s.status != "WAITING" {
				item["finishedAt"] = at.Format(timeLayout)
			}
		}
		steps[i] = item
	}
	return map[string]any{"id": e.id, "programId": "1", "pipelineId": e.pipeline.id, "status": e.status, "trigger": "MANUAL",
		"user": e.user, "createdAt": e.created.Format(timeLayout), "_embedded": map[string]any{"stepStates": steps},
		"_links": links(base, map[string]string{"pipeline": "program/1/pipeline/" + e.pipeline.id})}
}

// serveLog answers the signed address of a step log, as Cloud Manager's storage does; only a failed build has much to say.
func serveLog(w http.ResponseWriter, name string) {
	w.Header().Set("Content-Type", "text/plain")
	if !strings.HasSuffix(name, "-2.log") {
		_, _ = fmt.Fprintln(w, "[INFO] Step finished")
		return
	}
	_, _ = fmt.Fprint(w, `[INFO] Scanning for projects...
[INFO] Building Acme Sites 1.4.0-SNAPSHOT
[INFO] --- maven-compiler-plugin:3.13.0:compile (default-compile) @ acme.core ---
[INFO] Compiling 214 source files to /build/core/target/classes
[ERROR] COMPILATION ERROR :
[ERROR] /build/core/src/main/java/com/acme/core/models/LoginForm.java:[42,17] cannot find symbol
[ERROR]   symbol:   method getRedirectPath()
[ERROR]   location: variable config of type com.acme.core.config.LoginConfig
[INFO] BUILD FAILURE
[ERROR] Failed to execute goal maven-compiler-plugin:3.13.0:compile on project acme.core: Compilation failure
`)
}

func program(withLinks bool) map[string]any {
	related := map[string]string{"tenant": "tenant/acme"}
	if withLinks {
		related["pipelines"] = "program/1/pipelines"
		related["repositories"] = "program/1/repositories"
		related["environments"] = "program/1/environments"
	}
	return map[string]any{"id": "1", "name": "Acme", "type": "aem_cloud_service", "status": "ready", "tenantId": "acme", "_links": links("program/1", related)}
}

func environment(id, name, kind string) map[string]any {
	return map[string]any{"id": id, "programId": "1", "name": name, "type": kind, "status": "ready", "_links": links("program/1/environment/"+id, nil)}
}

// links builds HAL links: 'self', the given relations under Adobe's namespace, and one optional templated relation.
func links(self string, related map[string]string, templated ...string) map[string]any {
	result := map[string]any{"self": map[string]any{"href": "/api/" + self}}
	for name, href := range related {
		result[rel+name] = map[string]any{"href": "/api/" + href}
	}
	if len(templated) == 2 {
		result[rel+templated[0]] = map[string]any{"href": templated[1], "templated": true}
	}
	return result
}

func list(kind string, items ...any) map[string]any {
	return map[string]any{"_totalNumberOfItems": len(items), "_embedded": map[string]any{kind: items}}
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// serveGit serves an empty bare repository at 'repoPath' over HTTPS with 'git http-backend', asking for basic authentication
// as Cloud Manager's git does; it returns the repository's address and writes the server's certificate to caFile.
func serveGit(root, caFile string) string {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		log.Fatal(err)
	}
	repo := filepath.Join(root, repoPath)
	if out, err := exec.Command(gitBin, "init", "--quiet", "--bare", "--initial-branch=main", repo).CombinedOutput(); err != nil {
		log.Fatalf("cannot create the git repository: %s", out)
	}
	if out, err := exec.Command(gitBin, "-C", repo, "config", "http.receivepack", "true").CombinedOutput(); err != nil {
		log.Fatalf("cannot allow pushes to the git repository: %s", out)
	}
	backend := &cgi.Handler{Path: gitBin, Args: []string{"http-backend"}, Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"}}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, password, ok := r.BasicAuth(); !ok || user == "" || password == "" {
			w.Header().Set("WWW-Authenticate", `Basic realm="Cloud Manager git"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		backend.ServeHTTP(w, r)
	}))
	server.StartTLS()
	if caFile != "" {
		certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
		if err := os.WriteFile(caFile, certificate, 0o644); err != nil {
			log.Fatal(err)
		}
	}
	log.Printf("fake Cloud Manager git listening on %s/%s/", server.URL, repoPath)
	return server.URL + "/" + repoPath + "/"
}

// tip is the commit a branch of the repository points to, so an execution reports the commit it builds; empty without one.
func (f *fake) tip(branch string) string {
	if f.gitRoot == "" {
		return ""
	}
	out, err := exec.Command("git", "-C", filepath.Join(f.gitRoot, repoPath), "rev-parse", "--verify", "--quiet", "refs/heads/"+branch).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
