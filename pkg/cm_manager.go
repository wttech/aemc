package pkg

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/cm"
	"github.com/wttech/aemc/pkg/common/fmtx"
	"github.com/wttech/aemc/pkg/ims"
	"golang.org/x/oauth2"
)

// CloudManager reaches Adobe Cloud Manager with the credentials under 'cm.credentials'.
// Programs, environments and pipelines are addressed by name or ID, defaulting to 'cm.program.default' and alike.
type CloudManager struct {
	aem *AEM

	Program     string
	Environment string
	Pipeline    string
}

func NewCloudManager(aem *AEM) *CloudManager {
	cv := aem.config.Values()
	return &CloudManager{
		aem:         aem,
		Program:     cv.GetString("cm.program.default"),
		Environment: cv.GetString("cm.environment.default"),
		Pipeline:    cv.GetString("cm.pipeline.default"),
	}
}

// Client builds the API client; the token is shared for the whole run through the IMS manager.
func (m *CloudManager) Client() (*cm.Client, error) {
	cv := m.aem.config.Values()
	transport, err := m.transport()
	if err != nil {
		return nil, err
	}
	return cm.New(cm.Options{
		EntryURL:     cv.GetString("cm.api.entry_url"),
		RelPrefix:    cv.GetString("cm.api.rel_prefix"),
		Transport:    transport,
		Timeout:      cv.GetDuration("cm.api.timeout"),
		Retries:      cv.GetInt("cm.api.retries"),
		RetryWait:    cv.GetDuration("cm.api.retry_wait"),
		RetryMaxWait: cv.GetDuration("cm.api.retry_max_wait"),
		Debug:        cv.GetBool("cm.api.debug"),
		RequestLog:   redactCloudManagerRequestLog,
		ResponseLog:  redactCloudManagerResponseLog,
	}), nil
}

// transport authorizes requests with the Cloud Manager credentials, also those to the AEM Developer Console API of an RDE.
func (m *CloudManager) transport() (*cloudManagerTransport, error) {
	credentials, err := m.credentials()
	if err != nil {
		return nil, err
	}
	source, err := m.tokenSource(credentials)
	if err != nil {
		return nil, err
	}
	apiKey, orgID := credentials.Headers()
	return &cloudManagerTransport{source: source, apiKey: apiKey, orgID: orgID, base: http.DefaultTransport.(*http.Transport).Clone()}, nil
}

func (m *CloudManager) credentials() (cm.Credentials, error) {
	cv := m.aem.config.Values()
	const key = "cm.credentials"
	var settings map[string]any
	if cv.IsSet(key) {
		settings = cv.GetStringMap(key)
		for name := range settings {
			settings[name] = cv.Get(key + "." + name) // honours environment variable overrides
		}
	} else if settings = oauthEnvCredentials(); settings == nil {
		return nil, fmt.Errorf("set '%s' or the variables %s to reach Cloud Manager (see 'Getting a Cloud Manager credential' in docs/cloudmanager.md of AEM Compose)", key, strings.Join(lo.Map(oauthEnvVars, func(v [2]string, _ int) string { return v[1] }), ", "))
	}
	credentials, err := cm.ParseCredentials(settings)
	if err != nil {
		return nil, err
	}
	if oauth, ok := credentials.(cm.OAuthCredentials); ok && len(oauth.Scopes) == 0 {
		oauth.Scopes = cv.GetStringSlice("cm.ims.scopes")
		credentials = oauth
	}
	return credentials, nil
}

// oauthEnvVars are the variables the default aem.yml reads into 'cm.credentials' of type 'oauth': credential field and variable.
var oauthEnvVars = [][2]string{{"client_id", "AEM_CM_CLIENT_ID"}, {"client_secret", "AEM_CM_CLIENT_SECRET"}, {"org_id", "AEM_CM_ORG_ID"}}

// oauthEnvCredentials reads OAuth Server-to-Server credentials from oauthEnvVars when no config file sets 'cm.credentials',
// so a CI job or an ad hoc call needs no aem.yml; nil when none of the variables is set.
func oauthEnvCredentials() map[string]any {
	settings := map[string]any{"type": string(cm.CredentialsOAuth)}
	found := false
	for _, v := range oauthEnvVars {
		value := os.Getenv(v[1])
		found = found || value != ""
		settings[v[0]] = value
	}
	if !found {
		return nil
	}
	return settings
}

func (m *CloudManager) tokenSource(credentials cm.Credentials) (*ims.CachedSource, error) {
	cv := m.aem.config.Values()
	switch c := credentials.(type) {
	case cm.OAuthCredentials:
		key := "cloudmanager:oauth:" + hashed(c.ClientID+":"+c.ClientSecret)
		return m.aem.IMSManager().Source(key, true, func(client *http.Client) (oauth2.TokenSource, error) {
			return ims.NewClientCredentialsSource(client, cv.GetString("cm.ims.endpoint"), c.ClientID, c.ClientSecret, c.Scopes), nil
		})
	case cm.BearerCredentials:
		key := "cloudmanager:bearer:" + hashed(c.Token)
		if c.File != "" {
			key = "cloudmanager:bearer:file:" + c.File
		}
		return m.aem.IMSManager().Source(key, false, func(_ *http.Client) (oauth2.TokenSource, error) {
			data := []byte(c.Token)
			if c.File != "" {
				var err error
				if data, err = readCredentialsFile(c.File); err != nil {
					return nil, err
				}
			}
			token, err := ims.ParseAccessToken(data)
			if err != nil {
				return nil, err
			}
			return oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token}), nil
		})
	default:
		return nil, fmt.Errorf("unsupported Cloud Manager credentials of type '%s'", credentials.Type())
	}
}

// cloudManagerTransport adds the access token, API key and IMS organization to every request, and renews a rejected token once.
type cloudManagerTransport struct {
	source *ims.CachedSource
	apiKey string
	orgID  string
	base   http.RoundTripper
}

func (t *cloudManagerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := t.send(request)
	if err != nil || response.StatusCode != http.StatusUnauthorized {
		return response, err
	}
	t.source.Invalidate()
	if !t.source.Refreshable() || !replayable(request) {
		return response, nil
	}
	closeBody(response)
	retried, err := rewind(request)
	if err != nil {
		return nil, err
	}
	return t.send(retried)
}

func (t *cloudManagerTransport) send(request *http.Request) (*http.Response, error) {
	token, err := t.source.Token()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", cm.ErrToken, err)
	}
	authorized := request.Clone(request.Context())
	token.SetAuthHeader(authorized)
	authorized.Header.Set("x-api-key", t.apiKey)
	authorized.Header.Set("x-gw-ims-org-id", t.orgID)
	return t.base.RoundTrip(authorized)
}

// Programs lists the programs the credentials reach.
func (m *CloudManager) Programs(ctx context.Context) ([]cm.Program, error) {
	client, err := m.Client()
	if err != nil {
		return nil, err
	}
	return client.Programs(ctx)
}

// FindProgram reads the program named or identified by ref, or the default program when ref is empty.
func (m *CloudManager) FindProgram(ctx context.Context, ref string) (*cm.Client, *cm.Program, error) {
	client, err := m.Client()
	if err != nil {
		return nil, nil, err
	}
	ref = lo.Ternary(ref != "", ref, m.Program)
	if ref == "" {
		return nil, nil, fmt.Errorf("name the program with '--program' or 'cm.program.default'")
	}
	programs, err := client.Programs(ctx)
	if err != nil {
		return nil, nil, err
	}
	listed, err := findByRef(programs, ref, "program", func(p cm.Program) (string, string) { return p.ID, p.Name })
	if err != nil {
		return nil, nil, err
	}
	program, err := cm.Read[cm.Program](ctx, client, listed.Links)
	if err != nil {
		return nil, nil, err
	}
	program.IMSTenantID = listed.IMSTenantID
	return client, program, nil
}

// FindEnvironment reads the environment named or identified by ref in a program, or the default one when ref is empty.
func (m *CloudManager) FindEnvironment(ctx context.Context, programRef, ref string) (*cm.Client, *cm.Environment, error) {
	client, program, err := m.FindProgram(ctx, programRef)
	if err != nil {
		return nil, nil, err
	}
	ref = lo.Ternary(ref != "", ref, m.Environment)
	if ref == "" {
		return nil, nil, fmt.Errorf("name the environment with '--environment' or 'cm.environment.default'")
	}
	environments, err := client.Environments(ctx, *program)
	if err != nil {
		return nil, nil, err
	}
	environment, err := findByRef(environments, ref, "environment", func(e cm.Environment) (string, string) { return e.ID, e.Name })
	return client, environment, err
}

// FindPipeline reads the pipeline named or identified by ref in a program, or the default one when ref is empty.
func (m *CloudManager) FindPipeline(ctx context.Context, programRef, ref string) (*cm.Client, *cm.Program, *cm.Pipeline, error) {
	client, program, err := m.FindProgram(ctx, programRef)
	if err != nil {
		return nil, nil, nil, err
	}
	ref = lo.Ternary(ref != "", ref, m.Pipeline)
	if ref == "" {
		return nil, nil, nil, fmt.Errorf("name the pipeline with '--pipeline' or 'cm.pipeline.default'")
	}
	pipelines, err := client.Pipelines(ctx, *program)
	if err != nil {
		return nil, nil, nil, err
	}
	pipeline, err := findByRef(pipelines, ref, "pipeline", func(p cm.Pipeline) (string, string) { return p.ID, p.Name })
	return client, program, pipeline, err
}

// Identity is the IMS user the credentials act as, as Cloud Manager records it in 'execution.user'; empty when the token does not tell
// (Adobe behavior cm-execution-user).
func (m *CloudManager) Identity() string {
	credentials, err := m.credentials()
	if err != nil {
		return ""
	}
	source, err := m.tokenSource(credentials)
	if err != nil {
		return ""
	}
	token, err := source.Token()
	if err != nil {
		return ""
	}
	userID, err := ims.TokenUserID(token.AccessToken)
	if err != nil {
		log.Debugf("Cloud Manager identity is unknown: %s", err)
		return ""
	}
	return userID
}

// ExecutionSettings say how executions are awaited, after 'cm.execution.*' and 'cm.execution.step.*'.
func (m *CloudManager) ExecutionSettings() cm.ExecutionSettings {
	cv := m.aem.config.Values()
	return cm.ExecutionSettings{
		Interval:  cv.GetDuration("cm.execution.interval"),
		Timeout:   cv.GetDuration("cm.execution.timeout"),
		StartSkew: cv.GetDuration("cm.execution.start_skew"),
		Status: cm.Statuses{
			Terminal:      cv.GetStringSlice("cm.execution.status.terminal"),
			Success:       cv.GetStringSlice("cm.execution.status.success"),
			Cancelled:     cv.GetStringSlice("cm.execution.status.cancelled"),
			StepWaiting:   cv.GetStringSlice("cm.execution.step.status.waiting"),
			StepSuccess:   cv.GetStringSlice("cm.execution.step.status.success"),
			StepFailure:   cv.GetStringSlice("cm.execution.step.status.failure"),
			StepCancelled: cv.GetStringSlice("cm.execution.step.status.cancelled"),
		},
	}
}

// EnvironmentSettings say how environments are awaited, after 'cm.environment.*'.
func (m *CloudManager) EnvironmentSettings() cm.EnvironmentSettings {
	cv := m.aem.config.Values()
	return cm.EnvironmentSettings{
		Interval:       cv.GetDuration("cm.environment.interval"),
		Ready:          cv.GetStringSlice("cm.environment.status.ready"),
		Failure:        cv.GetStringSlice("cm.environment.status.failure"),
		RequestTimeout: cv.GetDuration("cm.api.timeout"),
	}
}

// RunPipeline starts a pipeline, or attaches to its running execution, as the identity of the configured credentials.
func (m *CloudManager) RunPipeline(ctx context.Context, client *cm.Client, pipeline cm.Pipeline, opts cm.RunOptions) (cm.PipelineRun, error) {
	return m.runner(client).Run(ctx, pipeline, opts)
}

// BeforePublish makes the pipeline free before a commit it is to build is pushed, as opts.IfBusy says (see cm.Runner.BeforePublish).
func (m *CloudManager) BeforePublish(ctx context.Context, client *cm.Client, pipeline cm.Pipeline, opts cm.RunOptions) (bool, error) {
	return m.runner(client).BeforePublish(ctx, pipeline, opts)
}

func (m *CloudManager) runner(client *cm.Client) cm.Runner {
	return cm.Runner{Client: client, Identity: m.Identity(), Settings: m.ExecutionSettings()}
}

// AwaitExecution polls an execution with the configured settings.
func (m *CloudManager) AwaitExecution(ctx context.Context, client *cm.Client, pipeline cm.Pipeline, execution cm.Execution, opts cm.AwaitOptions) (*cm.Execution, error) {
	return cm.AwaitExecution(ctx, client, pipeline, execution, m.ExecutionSettings(), opts)
}

// Decide tells a step of an execution to go on or to stop, judging its steps by the configured statuses.
func (m *CloudManager) Decide(ctx context.Context, client *cm.Client, pipeline cm.Pipeline, execution cm.Execution, opts cm.DecideOptions) (cm.StepDecided, error) {
	return cm.Decide(ctx, client, m.ExecutionSettings().Status, pipeline, execution, opts)
}

// NewAutoAdvancer advances the selected waiting steps while an execution is awaited, judging them by the configured statuses.
func (m *CloudManager) NewAutoAdvancer(ctx context.Context, client *cm.Client, pipeline cm.Pipeline, steps []cm.StepSelector, overrideMetrics bool, until cm.ExecutionUntil) (*cm.AutoAdvancer, error) {
	return cm.NewAutoAdvancer(ctx, client, m.ExecutionSettings().Status, pipeline, steps, overrideMetrics, until)
}

// LogReader reads step logs with the configured timeout and interval.
func (m *CloudManager) LogReader() cm.LogReader {
	cv := m.aem.config.Values()
	return cm.NewLogReader(cv.GetDuration("cm.execution.step.log.timeout"), cv.GetDuration("cm.execution.step.log.interval"))
}

// FailedStepLog is the end of the log of the step an execution failed at, so a CI job shows why without opening Cloud Manager;
// nil when err is no such failure or 'cm.execution.step.log.tail_lines' is 0.
func (m *CloudManager) FailedStepLog(ctx context.Context, client *cm.Client, err error) (*cm.StepState, []string, error) {
	var ended *cm.ExecutionEndedError
	lines := m.aem.config.Values().GetInt("cm.execution.step.log.tail_lines")
	if !errors.As(err, &ended) || ended.Step == nil || ended.Cancelled || lines <= 0 {
		return nil, nil, nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), client.CallBudget())
	defer cancel()
	step := ended.Step
	address, err := client.StepLogURL(ctx, *step, "")
	if err != nil {
		return step, nil, err
	}
	tail, err := m.LogReader().Tail(ctx, address, lines)
	return step, tail, err
}

// StepRunning tells whether a step still runs, reading its execution again.
func (m *CloudManager) StepRunning(ctx context.Context, client *cm.Client, pipeline cm.Pipeline, execution cm.Execution, step cm.StepState) (bool, error) {
	refreshed, err := client.Execution(ctx, pipeline, execution.ID)
	if err != nil {
		return false, err
	}
	return m.ExecutionSettings().Status.StepRunning(*refreshed, step.ID), nil
}

// ExecutionReport reads what CI shows of an execution: its steps and their quality-gate metrics.
func (m *CloudManager) ExecutionReport(ctx context.Context, client *cm.Client, program cm.Program, pipeline cm.Pipeline, execution cm.Execution) cm.ExecutionReport {
	return cm.NewExecutionReport(ctx, client, pipeline, execution, m.ExecutionURL(program, execution))
}

// redactCloudManagerResponseLog keeps the signed addresses of step logs out of the debug log, besides what every client hides.
func redactCloudManagerResponseLog(log *resty.ResponseLog) error {
	log.Body = cm.RedactSignedAddresses(log.Body)
	return redactResponseLog(log)
}

// CancelExecution cancels the current step of an execution, waiting for a step to run when none does yet.
func (m *CloudManager) CancelExecution(ctx context.Context, client *cm.Client, pipeline cm.Pipeline, execution cm.Execution, timeout time.Duration) (cm.StepDecided, error) {
	return cm.CancelExecution(ctx, client, m.ExecutionSettings(), pipeline, execution, timeout)
}

// AwaitStart polls a pipeline until it runs an execution.
func (m *CloudManager) AwaitStart(ctx context.Context, client *cm.Client, pipeline cm.Pipeline, timeout time.Duration) (*cm.Execution, error) {
	return cm.AwaitStart(ctx, client, pipeline, m.ExecutionSettings(), timeout)
}

// NewRefGuard guards the ref an execution builds, judging its steps by the configured statuses.
func (m *CloudManager) NewRefGuard(ctx context.Context, client *cm.Client, pipeline cm.Pipeline, ref, restoreTo string) *cm.RefGuard {
	return cm.NewRefGuard(ctx, client, m.ExecutionSettings().Status, pipeline, ref, restoreTo)
}

// AwaitEnvironment polls the environment named or identified by ref in a program until it is ready.
func (m *CloudManager) AwaitEnvironment(ctx context.Context, programRef, ref string, timeout time.Duration) (*cm.Environment, error) {
	read := func(ctx context.Context) (*cm.Environment, error) {
		_, environment, err := m.FindEnvironment(ctx, programRef, ref)
		return environment, err
	}
	return cm.AwaitEnvironment(ctx, lo.CoalesceOrEmpty(ref, m.Environment), read, m.EnvironmentSettings(), timeout)
}

// ExecutionURL is the address of an execution in Cloud Manager's web interface, after 'cm.ui.execution_url'.
func (m *CloudManager) ExecutionURL(program cm.Program, execution cm.Execution) string {
	if program.IMSTenantID == "" {
		return ""
	}
	return strings.NewReplacer(
		"{tenant}", program.IMSTenantID,
		"{program}", execution.ProgramID,
		"{pipeline}", execution.PipelineID,
		"{execution}", execution.ID,
	).Replace(m.aem.config.Values().GetString("cm.ui.execution_url"))
}

// findByRef matches an ID first, then a name; a name shared by several items is ambiguous.
func findByRef[T any](items []T, ref string, kind string, identify func(T) (string, string)) (*T, error) {
	if item, ok := lo.Find(items, func(i T) bool { id, _ := identify(i); return id == ref }); ok {
		return &item, nil
	}
	named := lo.Filter(items, func(i T, _ int) bool { _, name := identify(i); return name == ref })
	switch len(named) {
	case 1:
		return &named[0], nil
	case 0:
		names := lo.Map(items, func(i T, _ int) string { id, name := identify(i); return fmt.Sprintf("%s (%s)", name, id) })
		return nil, fmt.Errorf("%s %s not found; available: %s", kind, fmtx.Quote(ref), strings.Join(names, ", "))
	default:
		return nil, fmt.Errorf("%s name %s is ambiguous; use its ID", kind, fmtx.Quote(ref))
	}
}
