package cm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/wttech/aemc/pkg/common/httpx"
)

// ErrBusy tells that Cloud Manager refused to start a pipeline (412 Precondition Failed): it runs an execution already,
// or, when none runs, something else stands in the way, such as an environment being updated; the answer says which.
var ErrBusy = errors.New("pipeline is busy with another execution")

// Programs lists the programs of every tenant the credentials reach.
func (c *Client) Programs(ctx context.Context) ([]Program, error) {
	var tenants []Tenant
	if err := GetAll(ctx, c, c.opts.EntryURL, func(list tenantList) int {
		tenants = append(tenants, list.Embedded.Tenants...)
		return len(list.Embedded.Tenants)
	}); err != nil {
		return nil, err
	}
	var programs []Program
	for _, tenant := range tenants {
		href, err := c.Follow(tenant.Links, "programs", nil)
		if err != nil {
			return nil, err
		}
		if err := GetAll(ctx, c, href, func(list programList) int {
			for _, program := range list.Embedded.Programs {
				program.IMSTenantID = tenant.IMSTenantID
				programs = append(programs, program)
			}
			return len(list.Embedded.Programs)
		}); err != nil {
			return nil, err
		}
	}
	return programs, nil
}

// Read reads a resource again through its 'self' link, e.g. a program listed without its links to pipelines and environments.
func Read[T any](ctx context.Context, c *Client, links Links) (*T, error) {
	href, err := Self(links)
	if err != nil {
		return nil, err
	}
	result := new(T)
	if err := c.Get(ctx, href, result); err != nil {
		return nil, err
	}
	return result, nil
}

func (c *Client) Environments(ctx context.Context, program Program) ([]Environment, error) {
	href, err := c.Follow(program.Links, "environments", nil)
	if err != nil {
		return nil, err
	}
	var environments []Environment
	err = GetAll(ctx, c, href, func(list environmentList) int {
		environments = append(environments, list.Embedded.Environments...)
		return len(list.Embedded.Environments)
	})
	return environments, err
}

func (c *Client) Pipelines(ctx context.Context, program Program) ([]Pipeline, error) {
	href, err := c.Follow(program.Links, "pipelines", nil)
	if err != nil {
		return nil, err
	}
	var pipelines []Pipeline
	err = GetAll(ctx, c, href, func(list pipelineList) int {
		pipelines = append(pipelines, list.Embedded.Pipelines...)
		return len(list.Embedded.Pipelines)
	})
	return pipelines, err
}

// Repositories lists the git repositories of a program.
func (c *Client) Repositories(ctx context.Context, program Program) ([]Repository, error) {
	href, err := c.Follow(program.Links, "repositories", nil)
	if err != nil {
		return nil, err
	}
	var repositories []Repository
	err = GetAll(ctx, c, href, func(list repositoryList) int {
		repositories = append(repositories, list.Embedded.Repositories...)
		return len(list.Embedded.Repositories)
	})
	return repositories, err
}

// SetRef points the build phases of a pipeline at a git branch or tag ('refs/tags/…') and returns the updated pipeline.
func (c *Client) SetRef(ctx context.Context, pipeline Pipeline, ref string) (*Pipeline, error) {
	href, err := Self(pipeline.Links)
	if err != nil {
		return nil, err
	}
	var phases []PipelinePhase
	for _, phase := range pipeline.Phases {
		if phase.Type == PhaseBuild {
			phases = append(phases, PipelinePhase{Name: phase.Name, Type: PhaseBuild, RepositoryID: phase.RepositoryID, Branch: ref})
		}
	}
	updated := new(Pipeline)
	if err := c.Patch(ctx, href, map[string]any{"phases": phases}, updated); err != nil {
		return nil, err
	}
	return updated, nil
}

// DeleteCache clears the build cache of a pipeline.
func (c *Client) DeleteCache(ctx context.Context, pipeline Pipeline) error {
	href, err := c.Follow(pipeline.Links, "cache", nil)
	if err != nil {
		return err
	}
	return c.Delete(ctx, href)
}

// CurrentExecution is the running execution of a pipeline, nil when the pipeline is idle (404 Not Found).
func (c *Client) CurrentExecution(ctx context.Context, pipeline Pipeline) (*Execution, error) {
	href, err := c.Follow(pipeline.Links, "execution", nil)
	if err != nil {
		return nil, err
	}
	execution := new(Execution)
	if err := c.Get(ctx, href, execution); err != nil {
		if HasStatus(err, http.StatusNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return execution, nil
}

// StartExecution starts a pipeline in a mode, or in the one Cloud Manager picks when mode is empty; ErrBusy when it already runs one.
func (c *Client) StartExecution(ctx context.Context, pipeline Pipeline, mode string) (*Execution, error) {
	href, err := c.Follow(pipeline.Links, "execution", nil)
	if err != nil {
		return nil, err
	}
	if mode != "" {
		// the link has no template for the mode, so it is added to the followed link (as Adobe's own SDK does)
		parsed, err := url.Parse(href)
		if err != nil {
			return nil, fmt.Errorf("cannot parse the link to start pipeline '%s': %w", pipeline.Name, err)
		}
		query := parsed.Query()
		query.Set("pipelineExecutionMode", mode)
		parsed.RawQuery = query.Encode()
		href = parsed.String()
	}
	execution := new(Execution)
	if err := c.Put(ctx, href, map[string]any{}, execution); err != nil {
		if HasStatus(err, http.StatusPreconditionFailed) {
			return nil, fmt.Errorf("%w: %w", ErrBusy, err)
		}
		return nil, err
	}
	return execution, nil
}

// Execution reads an execution of a pipeline by its ID.
func (c *Client) Execution(ctx context.Context, pipeline Pipeline, id string) (*Execution, error) {
	href, err := c.Follow(pipeline.Links, "execution/id", map[string]string{"executionId": id})
	if err != nil {
		return nil, err
	}
	execution := new(Execution)
	if err := c.Get(ctx, href, execution); err != nil {
		return nil, err
	}
	return execution, nil
}

// Executions lists the latest executions of a pipeline, newest first: the first page only, as the history is long.
func (c *Client) Executions(ctx context.Context, pipeline Pipeline) ([]Execution, error) {
	href, err := c.Follow(pipeline.Links, "executions", nil)
	if err != nil {
		return nil, err
	}
	var list executionList
	if err := c.Get(ctx, href, &list); err != nil {
		return nil, err
	}
	return list.Embedded.Executions, nil
}

// StepMetrics reads the quality-gate metrics of a step.
func (c *Client) StepMetrics(ctx context.Context, step StepState) (*StepMetrics, error) {
	if _, ok := step.Links[c.Rel(relMetrics)]; !ok {
		return nil, fmt.Errorf("step '%s' has no metrics", step.Label())
	}
	href, err := c.Follow(step.Links, relMetrics, nil)
	if err != nil {
		return nil, err
	}
	metrics := new(StepMetrics)
	if err := c.Get(ctx, href, metrics); err != nil {
		return nil, err
	}
	return metrics, nil
}

// StepLogURL is the signed, short-lived address of a step log; file names another log of the step, e.g. 'sonarLogFile'.
// The address is outside the Cloud Manager API, so it is read without the credentials.
func (c *Client) StepLogURL(ctx context.Context, step StepState, file string) (string, error) {
	if _, ok := step.Links[c.Rel(relLogs)]; !ok {
		return "", fmt.Errorf("step '%s' has no log", step.Label())
	}
	href, err := c.Follow(step.Links, relLogs, nil)
	if err != nil {
		return "", err
	}
	if file != "" {
		href += "?file=" + url.QueryEscape(file)
	}
	var log stepLog
	if err := c.Get(ctx, href, &log); err != nil {
		return "", err
	}
	if log.Redirect == "" {
		return "", fmt.Errorf("Cloud Manager API gave no address of the log of step '%s'", step.Label())
	}
	return log.Redirect, nil
}

// putStep sends a decision to a step through one of its links, 'pipeline/advance' or 'pipeline/cancel'.
func (c *Client) putStep(ctx context.Context, step StepState, rel string, body any) error {
	href, err := c.Follow(step.Links, rel, nil)
	if err != nil {
		return fmt.Errorf("step '%s' (%s) offers no '%s': %w", step.Label(), step.Status, rel, err)
	}
	return c.Put(ctx, href, body, nil)
}

// Variables lists the variables of an environment or a pipeline, following its 'variables' link.
func (c *Client) Variables(ctx context.Context, links Links) ([]Variable, error) {
	href, err := c.Follow(links, "variables", nil)
	if err != nil {
		return nil, err
	}
	var list variableList
	if err := c.Get(ctx, href, &list); err != nil {
		return nil, err
	}
	return list.Embedded.Variables, nil
}

// SetVariables sends variable changes in one request, as each request applies them anew (an environment updates);
// an empty value deletes a variable. The answer is not read: the variables are listed again for their state.
func (c *Client) SetVariables(ctx context.Context, links Links, changes []Variable) error {
	href, err := c.Follow(links, "variables", nil)
	if err != nil {
		return err
	}
	return c.Patch(ctx, href, variableUpdates(changes), nil)
}

// EnvironmentRDE is the type of a Rapid Development Environment.
const EnvironmentRDE = "rde"

// AuthorURL is the address of an environment's author service, e.g. 'https://author-p1-e2.adobeaemcloud.com'.
func (c *Client) AuthorURL(environment Environment) (string, error) {
	link, ok := environment.Links[c.Rel("author")]
	if !ok || link.Href == "" {
		return "", fmt.Errorf("environment '%s' has no author address in Cloud Manager; it may still be created", environment.Name)
	}
	if !strings.HasPrefix(httpx.Origin(link.Href), httpx.Scheme(c.opts.EntryURL)+"://") {
		// the Cloud Manager credentials go there too, so never over a weaker scheme than to the API itself
		return "", fmt.Errorf("environment '%s' has an author address '%s' not using %s like the Cloud Manager API; refusing to send the credentials there", environment.Name, link.Href, httpx.Scheme(c.opts.EntryURL))
	}
	return strings.TrimSuffix(link.Href, "/"), nil
}

// ResetEnvironment starts resetting a Rapid Development Environment to its initial state, removing what was installed;
// the environment has no link for it, so its address is built as Adobe's RDE plugin does (Adobe behavior cm-rde-reset-address).
func (c *Client) ResetEnvironment(ctx context.Context, environment Environment) error {
	href, err := Self(environment.Links)
	if err != nil {
		return err
	}
	return c.Put(ctx, strings.TrimSuffix(href, "/")+"/reset", nil, nil)
}
