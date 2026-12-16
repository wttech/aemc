package cm

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// Models are tolerant readers (Fowler): they hold only the fields AEM Compose uses, unknown fields are ignored and statuses stay strings,
// so a value Adobe adds is evaluated against configured status sets instead of failing a decode.

type Tenant struct {
	ID          string `json:"id" yaml:"id"`
	IMSOrgID    string `json:"imsOrgId" yaml:"ims_org_id"`
	IMSTenantID string `json:"imsTenantId" yaml:"ims_tenant_id"`
	Links       Links  `json:"_links" yaml:"-"`
}

type tenantList struct {
	page
	Embedded struct {
		Tenants []Tenant `json:"tenants"`
	} `json:"_embedded"`
}

type Program struct {
	ID       string `json:"id" yaml:"id"`
	Name     string `json:"name" yaml:"name"`
	Type     string `json:"type" yaml:"type"`
	Status   string `json:"status" yaml:"status"`
	TenantID string `json:"tenantId" yaml:"tenant_id"`
	// IMSTenantID comes from the tenant the program was listed under; Cloud Manager's web addresses use it (Adobe behavior cm-web-address-tenant).
	IMSTenantID string `json:"imsTenantId,omitempty" yaml:"ims_tenant_id,omitempty"`
	Links       Links  `json:"_links" yaml:"-"`
}

type programList struct {
	page
	Embedded struct {
		Programs []Program `json:"programs"`
	} `json:"_embedded"`
}

type Environment struct {
	ID        string `json:"id" yaml:"id"`
	ProgramID string `json:"programId" yaml:"program_id"`
	Name      string `json:"name" yaml:"name"`
	Type      string `json:"type" yaml:"type"`
	Status    string `json:"status" yaml:"status"`
	Region    string `json:"region,omitempty" yaml:"region,omitempty"`
	// LogOptions are the logs Cloud Manager keeps of the environment.
	LogOptions []LogOption `json:"availableLogOptions,omitempty" yaml:"log_options,omitempty"`
	Links      Links       `json:"_links" yaml:"-"`
}

type environmentList struct {
	page
	Embedded struct {
		Environments []Environment `json:"environments"`
	} `json:"_embedded"`
}

type Pipeline struct {
	ID             string          `json:"id" yaml:"id"`
	ProgramID      string          `json:"programId" yaml:"program_id"`
	Name           string          `json:"name" yaml:"name"`
	Trigger        string          `json:"trigger" yaml:"trigger"`
	Status         string          `json:"status" yaml:"status"`
	LastStartedAt  string          `json:"lastStartedAt,omitempty" yaml:"last_started_at,omitempty"`
	LastFinishedAt string          `json:"lastFinishedAt,omitempty" yaml:"last_finished_at,omitempty"`
	Phases         []PipelinePhase `json:"phases" yaml:"phases"`
	Links          Links           `json:"_links" yaml:"-"`
}

// PipelinePhase is a phase of a pipeline; a build phase names the git ref it builds.
type PipelinePhase struct {
	Name            string `json:"name,omitempty" yaml:"name,omitempty"`
	Type            string `json:"type" yaml:"type"`
	RepositoryID    string `json:"repositoryId,omitempty" yaml:"repository_id,omitempty"`
	Branch          string `json:"branch,omitempty" yaml:"branch,omitempty"`
	EnvironmentID   string `json:"environmentId,omitempty" yaml:"environment_id,omitempty"`
	EnvironmentType string `json:"environmentType,omitempty" yaml:"environment_type,omitempty"`
}

// PhaseBuild is the phase type that builds code from a git ref.
const PhaseBuild = "BUILD"

// Ref is the git ref of the build phases, empty for a pipeline without one.
func (p Pipeline) Ref() string {
	for _, phase := range p.Phases {
		if phase.Type == PhaseBuild {
			return phase.Branch
		}
	}
	return ""
}

type pipelineList struct {
	page
	Embedded struct {
		Pipelines []Pipeline `json:"pipelines"`
	} `json:"_embedded"`
}

// Repository is a git repository of a program. Cloud Manager hosts it ('standard'), or it is a repository of the
// customer's own git service that Cloud Manager reads (Bring Your Own Git).
type Repository struct {
	ID            string `json:"id" yaml:"id"`
	ProgramID     string `json:"programId" yaml:"program_id"`
	Name          string `json:"repo" yaml:"name"`
	Description   string `json:"description,omitempty" yaml:"description,omitempty"`
	Type          string `json:"type,omitempty" yaml:"type,omitempty"`
	RepositoryURL string `json:"repositoryUrl,omitempty" yaml:"repository_url,omitempty"`
	Links         Links  `json:"_links" yaml:"-"`
}

// RepositoryHosted is the type of a repository Cloud Manager hosts.
const RepositoryHosted = "standard"

// Hosted tells whether Cloud Manager hosts the repository, so code is pushed to it; a repository without a type is taken as hosted.
func (r Repository) Hosted() bool {
	return r.Type == "" || r.Type == RepositoryHosted
}

type repositoryList struct {
	page
	Embedded struct {
		Repositories []Repository `json:"repositories"`
	} `json:"_embedded"`
}

// BuildPhase is the first build phase of the pipeline; ok is false for a pipeline that builds no code from git.
func (p Pipeline) BuildPhase() (PipelinePhase, bool) {
	for _, phase := range p.Phases {
		if phase.Type == PhaseBuild {
			return phase, true
		}
	}
	return PipelinePhase{}, false
}

// TriggerOnCommit is the trigger of an execution a push to the branch the pipeline builds started.
const TriggerOnCommit = "ON_COMMIT"

type Execution struct {
	ID         string `json:"id" yaml:"id"`
	ProgramID  string `json:"programId" yaml:"program_id"`
	PipelineID string `json:"pipelineId" yaml:"pipeline_id"`
	Status     string `json:"status" yaml:"status"`
	Trigger    string `json:"trigger" yaml:"trigger"`
	// Mode is the pipeline execution mode, e.g. ModeEmergency; empty when Cloud Manager tells none.
	Mode       string `json:"pipelineExecutionMode,omitempty" yaml:"mode,omitempty"`
	User       string `json:"user,omitempty" yaml:"user,omitempty"`
	CreatedAt  string `json:"createdAt,omitempty" yaml:"created_at,omitempty"`
	FinishedAt string `json:"finishedAt,omitempty" yaml:"finished_at,omitempty"`
	Embedded   struct {
		StepStates []StepState `json:"stepStates" yaml:"step_states"`
	} `json:"_embedded" yaml:"embedded"`
	Links Links `json:"_links" yaml:"-"`
}

// Steps are the step states in execution order.
func (e Execution) Steps() []StepState {
	return e.Embedded.StepStates
}

// Branch is the git branch or tag the execution builds, once its build step tells; empty before.
func (e Execution) Branch() string {
	for _, step := range e.Steps() {
		if step.Action == ActionBuild && step.Branch != "" {
			return step.Branch
		}
	}
	return ""
}

// StartedBy names who started the execution: its user, or its trigger when Cloud Manager records none or one of its own
// system users (Adobe behavior cm-system-user).
func (e Execution) StartedBy() string {
	if e.User == "" || strings.HasPrefix(e.User, "__") {
		return e.Trigger
	}
	return e.User
}

// CommitID is the git commit the execution builds, once its build step tells; empty before (Adobe behavior cm-build-commit).
func (e Execution) CommitID() string {
	for _, step := range e.Steps() {
		if step.Action == ActionBuild && step.CommitID != "" {
			return step.CommitID
		}
	}
	return ""
}

// CreatedTime is when the execution was created; zero when Cloud Manager gave no parsable time.
func (e Execution) CreatedTime() time.Time {
	created, err := time.Parse(timeLayout, e.CreatedAt)
	if err != nil {
		return time.Time{}
	}
	return created
}

// ActionBuild is the action of the step that builds the code.
const ActionBuild = "build"

// timeLayout is how Cloud Manager writes times, e.g. '2026-12-08T10:00:00.000+0000'.
const timeLayout = "2006-01-02T15:04:05.000-0700"

type executionList struct {
	page
	Embedded struct {
		Executions []Execution `json:"executions"`
	} `json:"_embedded"`
}

type StepState struct {
	ID              string      `json:"id" yaml:"id"`
	StepID          string      `json:"stepId" yaml:"step_id"`
	PhaseID         string      `json:"phaseId" yaml:"phase_id"`
	Action          string      `json:"action" yaml:"action"`
	Status          string      `json:"status" yaml:"status"`
	EnvironmentType string      `json:"environmentType,omitempty" yaml:"environment_type,omitempty"`
	Environment     string      `json:"environment,omitempty" yaml:"environment,omitempty"`
	Branch          string      `json:"branch,omitempty" yaml:"branch,omitempty"`
	CommitID        string      `json:"commitId,omitempty" yaml:"commit_id,omitempty"`
	StartedAt       string      `json:"startedAt,omitempty" yaml:"started_at,omitempty"`
	FinishedAt      string      `json:"finishedAt,omitempty" yaml:"finished_at,omitempty"`
	Details         StepDetails `json:"details" yaml:"details,omitempty"`
	Links           Links       `json:"_links" yaml:"-"`
}

// StepDetails carries the AMS deploy commands of a deploy step.
type StepDetails struct {
	DeployCommands         DeployCommands `json:"deployCommands,omitempty" yaml:"deploy_commands,omitempty"`
	CurrentDeployCommandID FlexString     `json:"currentDeployCommandId,omitempty" yaml:"current_deploy_command_id,omitempty"`
}

// DeployCommand is one command of an AMS deploy step, e.g. detaching a dispatcher from the load balancer.
type DeployCommand struct {
	ID       FlexString `json:"id" yaml:"id"`
	Type     string     `json:"type" yaml:"type"`
	Instance string     `json:"instance,omitempty" yaml:"instance,omitempty"`
}

// DeployCommands reads the deploy commands as an array, or as a string holding that array, which the API specification declares.
type DeployCommands []DeployCommand

func (d *DeployCommands) UnmarshalJSON(data []byte) error {
	var encoded string
	if err := json.Unmarshal(data, &encoded); err == nil {
		if encoded == "" {
			return nil
		}
		data = []byte(encoded)
	}
	var commands []DeployCommand
	if err := json.Unmarshal(data, &commands); err != nil {
		return err
	}
	*d = commands
	return nil
}

// FlexString reads an identifier given as a string or a number.
type FlexString string

func (f *FlexString) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		*f = FlexString(text)
		return nil
	}
	var number json.Number
	if err := json.Unmarshal(data, &number); err != nil {
		return err
	}
	*f = FlexString(number.String())
	return nil
}

func (f FlexString) String() string {
	return string(f)
}

// Int is the identifier as a number, for ordering deploy commands; zero when it is not one.
func (f FlexString) Int() int {
	n, _ := strconv.Atoi(string(f))
	return n
}

// StepMetrics are the quality-gate metrics of a step, e.g. code quality or performance.
type StepMetrics struct {
	Metrics []Metric `json:"metrics" yaml:"metrics"`
}

// Metric is one quality-gate metric. Overriding a failed one sends it back as read, so the fields aemc does not know are kept.
type Metric struct {
	ID            FlexString `json:"id,omitempty" yaml:"id,omitempty"`
	KPI           string     `json:"kpi" yaml:"kpi"`
	Severity      string     `json:"severity" yaml:"severity"`
	Passed        bool       `json:"passed" yaml:"passed"`
	Override      bool       `json:"override,omitempty" yaml:"override,omitempty"`
	ActualValue   FlexString `json:"actualValue,omitempty" yaml:"actual_value,omitempty"`
	ExpectedValue FlexString `json:"expectedValue,omitempty" yaml:"expected_value,omitempty"`
	Comparator    string     `json:"comparator,omitempty" yaml:"comparator,omitempty"`
	raw           map[string]any
}

func (m *Metric) UnmarshalJSON(data []byte) error {
	type plain Metric
	var parsed plain
	if err := json.Unmarshal(data, &parsed); err != nil {
		return err
	}
	if err := json.Unmarshal(data, &parsed.raw); err != nil {
		return err
	}
	*m = Metric(parsed)
	return nil
}

// Severities of metrics: a failed critical metric fails the pipeline, a failed important one holds it until someone
// overrides it, a failed informational one only informs.
const (
	SeverityCritical      = "critical"
	SeverityImportant     = "important"
	SeverityInformational = "informational"
)

// Blocking tells whether the metric failed and holds the pipeline until someone overrides it.
func (m Metric) Blocking() bool {
	return m.Severity == SeverityImportant && !m.Passed
}

// Failed tells whether the metric failed a quality gate: any severity but informational, unless it was overridden.
func (m Metric) Failed() bool {
	return !m.Passed && !m.Override && m.Severity != SeverityInformational
}

// overridden is the metric as read, marked to be overridden.
func (m Metric) overridden() map[string]any {
	result := map[string]any{}
	for key, value := range m.raw {
		result[key] = value
	}
	result["override"] = true
	return result
}

// stepLog points at a step log; Cloud Manager answers with a short-lived signed address outside its API (Adobe behavior cm-step-log-address).
type stepLog struct {
	Redirect string `json:"redirect"`
}
