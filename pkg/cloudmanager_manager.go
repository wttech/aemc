package pkg

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/cloudmanager"
	"github.com/wttech/aemc/pkg/ims"
	"golang.org/x/oauth2"
)

// CloudManager reaches Adobe Cloud Manager with the credentials under 'cloudmanager.credentials'.
// Programs, environments and pipelines are addressed by name or ID, defaulting to 'cloudmanager.program' and alike.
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
		Program:     cv.GetString("cloudmanager.program"),
		Environment: cv.GetString("cloudmanager.environment"),
		Pipeline:    cv.GetString("cloudmanager.pipeline"),
	}
}

// Client builds the API client; the token is shared for the whole run through the IMS manager.
func (cm *CloudManager) Client() (*cloudmanager.Client, error) {
	cv := cm.aem.config.Values()
	credentials, err := cm.credentials()
	if err != nil {
		return nil, err
	}
	source, err := cm.tokenSource(credentials)
	if err != nil {
		return nil, err
	}
	apiKey, orgID := credentials.Headers()
	return cloudmanager.New(cloudmanager.Options{
		EntryURL:     cv.GetString("cloudmanager.api.entry_url"),
		RelPrefix:    cv.GetString("cloudmanager.api.rel_prefix"),
		Transport:    &cloudManagerTransport{source: source, apiKey: apiKey, orgID: orgID, base: http.DefaultTransport.(*http.Transport).Clone()},
		Timeout:      cv.GetDuration("cloudmanager.api.timeout"),
		Retries:      cv.GetInt("cloudmanager.api.retries"),
		RetryWait:    cv.GetDuration("cloudmanager.api.retry_wait"),
		RetryMaxWait: cv.GetDuration("cloudmanager.api.retry_max_wait"),
		Debug:        cv.GetBool("cloudmanager.api.debug"),
		RequestLog:   redactRequestLog,
		ResponseLog:  redactResponseLog,
	}), nil
}

func (cm *CloudManager) credentials() (cloudmanager.Credentials, error) {
	cv := cm.aem.config.Values()
	const key = "cloudmanager.credentials"
	if !cv.IsSet(key) {
		return nil, fmt.Errorf("set '%s' to reach Cloud Manager (see README, section Cloud Manager)", key)
	}
	settings := cv.GetStringMap(key)
	for name := range settings {
		settings[name] = cv.Get(key + "." + name) // honours environment variable overrides
	}
	credentials, err := cloudmanager.ParseCredentials(settings)
	if err != nil {
		return nil, err
	}
	if oauth, ok := credentials.(cloudmanager.OAuthCredentials); ok && len(oauth.Scopes) == 0 {
		oauth.Scopes = cv.GetStringSlice("cloudmanager.ims.scopes")
		credentials = oauth
	}
	return credentials, nil
}

func (cm *CloudManager) tokenSource(credentials cloudmanager.Credentials) (*ims.CachedSource, error) {
	cv := cm.aem.config.Values()
	switch c := credentials.(type) {
	case cloudmanager.OAuthCredentials:
		key := "cloudmanager:oauth:" + hashed(c.ClientID+":"+c.ClientSecret)
		return cm.aem.IMSManager().Source(key, true, func(client *http.Client) (oauth2.TokenSource, error) {
			return ims.NewClientCredentialsSource(client, cv.GetString("cloudmanager.ims.endpoint"), c.ClientID, c.ClientSecret, c.Scopes), nil
		})
	case cloudmanager.BearerCredentials:
		key := "cloudmanager:bearer:" + hashed(c.Token)
		if c.File != "" {
			key = "cloudmanager:bearer:file:" + c.File
		}
		return cm.aem.IMSManager().Source(key, false, func(_ *http.Client) (oauth2.TokenSource, error) {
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
		return nil, fmt.Errorf("cannot obtain an IMS access token for Cloud Manager: %w", err)
	}
	authorized := request.Clone(request.Context())
	token.SetAuthHeader(authorized)
	authorized.Header.Set("x-api-key", t.apiKey)
	authorized.Header.Set("x-gw-ims-org-id", t.orgID)
	return t.base.RoundTrip(authorized)
}

// Programs lists the programs the credentials reach.
func (cm *CloudManager) Programs() ([]cloudmanager.Program, error) {
	client, err := cm.Client()
	if err != nil {
		return nil, err
	}
	return client.Programs(context.Background())
}

// FindProgram reads the program named or identified by ref, or the default program when ref is empty.
func (cm *CloudManager) FindProgram(ref string) (*cloudmanager.Client, *cloudmanager.Program, error) {
	client, err := cm.Client()
	if err != nil {
		return nil, nil, err
	}
	ref = lo.Ternary(ref != "", ref, cm.Program)
	if ref == "" {
		return nil, nil, fmt.Errorf("name the program with '--program' or 'cloudmanager.program'")
	}
	programs, err := client.Programs(context.Background())
	if err != nil {
		return nil, nil, err
	}
	listed, err := findByRef(programs, ref, "program", func(p cloudmanager.Program) (string, string) { return p.ID, p.Name })
	if err != nil {
		return nil, nil, err
	}
	program, err := cloudmanager.Read[cloudmanager.Program](context.Background(), client, listed.Links)
	if err != nil {
		return nil, nil, err
	}
	program.IMSTenantID = listed.IMSTenantID
	return client, program, nil
}

// FindEnvironment reads the environment named or identified by ref in a program, or the default one when ref is empty.
func (cm *CloudManager) FindEnvironment(programRef, ref string) (*cloudmanager.Client, *cloudmanager.Environment, error) {
	client, program, err := cm.FindProgram(programRef)
	if err != nil {
		return nil, nil, err
	}
	ref = lo.Ternary(ref != "", ref, cm.Environment)
	if ref == "" {
		return nil, nil, fmt.Errorf("name the environment with '--environment' or 'cloudmanager.environment'")
	}
	environments, err := client.Environments(context.Background(), *program)
	if err != nil {
		return nil, nil, err
	}
	environment, err := findByRef(environments, ref, "environment", func(e cloudmanager.Environment) (string, string) { return e.ID, e.Name })
	return client, environment, err
}

// FindPipeline reads the pipeline named or identified by ref in a program, or the default one when ref is empty.
func (cm *CloudManager) FindPipeline(programRef, ref string) (*cloudmanager.Client, *cloudmanager.Program, *cloudmanager.Pipeline, error) {
	client, program, err := cm.FindProgram(programRef)
	if err != nil {
		return nil, nil, nil, err
	}
	ref = lo.Ternary(ref != "", ref, cm.Pipeline)
	if ref == "" {
		return nil, nil, nil, fmt.Errorf("name the pipeline with '--pipeline' or 'cloudmanager.pipeline'")
	}
	pipelines, err := client.Pipelines(context.Background(), *program)
	if err != nil {
		return nil, nil, nil, err
	}
	pipeline, err := findByRef(pipelines, ref, "pipeline", func(p cloudmanager.Pipeline) (string, string) { return p.ID, p.Name })
	return client, program, pipeline, err
}

// Identity is the IMS user the credentials act as, as Cloud Manager records it in 'execution.user'; empty when the token does not tell.
func (cm *CloudManager) Identity() string {
	credentials, err := cm.credentials()
	if err != nil {
		return ""
	}
	source, err := cm.tokenSource(credentials)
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

// ExecutionURL is the address of an execution in Cloud Manager's web interface, after 'cloudmanager.ui.execution_url'.
func (cm *CloudManager) ExecutionURL(program cloudmanager.Program, execution cloudmanager.Execution) string {
	if program.IMSTenantID == "" {
		return ""
	}
	return strings.NewReplacer(
		"{tenant}", program.IMSTenantID,
		"{program}", execution.ProgramID,
		"{pipeline}", execution.PipelineID,
		"{execution}", execution.ID,
	).Replace(cm.aem.config.Values().GetString("cloudmanager.ui.execution_url"))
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
		return nil, fmt.Errorf("%s '%s' not found; available: %s", kind, ref, strings.Join(names, ", "))
	default:
		return nil, fmt.Errorf("%s name '%s' is ambiguous; use its ID", kind, ref)
	}
}
