package cm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/common/fmtx"
)

// Variable types of Cloud Manager; a secret's value is write-only, so Cloud Manager never returns it.
const (
	VariableString = "string"
	VariableSecret = "secretString"
)

// Limits of variables, as Cloud Manager's API specification states them.
const (
	variableNameMin   = 2
	variableNameMax   = 100
	variableValueMax  = 2048
	variableSecretMax = 500 // a secret value must be shorter
)

var variableName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z_0-9]*$`)

// Variable is a variable of an environment or a pipeline, identified by its name and service: one name may be set per service.
type Variable struct {
	Name    string `json:"name" yaml:"name"`
	Value   string `json:"value,omitempty" yaml:"value,omitempty"`
	Type    string `json:"type,omitempty" yaml:"type,omitempty"`
	Service string `json:"service,omitempty" yaml:"service,omitempty"`
	Status  string `json:"status,omitempty" yaml:"status,omitempty"`
}

type variableList struct {
	Embedded struct {
		Variables []Variable `json:"variables"`
	} `json:"_embedded"`
}

// variableUpdate is a change as Cloud Manager takes it; an empty value deletes the variable, so the value is always sent.
type variableUpdate struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	Type    string `json:"type,omitempty"`
	Service string `json:"service,omitempty"`
}

// Secret tells whether the value is write-only.
func (v Variable) Secret() bool { return v.Type == VariableSecret }

// Label names a variable for messages: its name, and its service when it has one.
func (v Variable) Label() string {
	if v.Service == "" {
		return v.Name
	}
	return fmt.Sprintf("%s (%s)", v.Name, v.Service)
}

func (v Variable) same(other Variable) bool {
	return v.Name == other.Name && v.Service == other.Service
}

func (v Variable) kind() string { return lo.CoalesceOrEmpty(v.Type, VariableString) }

// validate checks what Cloud Manager's API specification states about a variable to save, before anything is sent.
func (v Variable) validate() error {
	switch {
	case len(v.Name) < variableNameMin || len(v.Name) > variableNameMax:
		return fmt.Errorf("variable name '%s' must have %d to %d characters", v.Name, variableNameMin, variableNameMax)
	case !variableName.MatchString(v.Name):
		return fmt.Errorf("variable name '%s' may hold only letters, digits and '_', and must not begin with a digit", v.Name)
	case v.kind() != VariableString && v.kind() != VariableSecret:
		return fmt.Errorf("variable %s has type '%s'; it must be '%s' or '%s'", v.Label(), v.Type, VariableString, VariableSecret)
	case v.Value == "":
		return fmt.Errorf("variable %s has no value; an empty value would delete it, which is what 'variable delete' does", v.Label())
	case v.Secret() && len(v.Value) >= variableSecretMax:
		return fmt.Errorf("secret variable %s must be shorter than %d characters", v.Label(), variableSecretMax)
	case len(v.Value) > variableValueMax:
		return fmt.Errorf("variable %s must have at most %d characters", v.Label(), variableValueMax)
	}
	return nil
}

// VariablePlan is what saving or deleting variables changes; only Changes are sent, in one request.
type VariablePlan struct {
	Changes   []Variable // new or changed values; an empty value deletes
	Kept      []Variable // existing secrets left as they are, as their values cannot be compared
	Unchanged []Variable // equal already, or absent when deleting
}

// Deletions are the changes that delete a variable.
func (p VariablePlan) Deletions() []Variable {
	return lo.Filter(p.Changes, func(v Variable, _ int) bool { return v.Value == "" })
}

// PlanSave compares the variables to save with the current ones. An existing secret is kept unless force is set,
// as its value cannot be read back (Ansible's 'update_password: on_create'). A type change, an invalid or a repeated
// variable refuses the whole batch, so nothing is sent.
func (s VariableScope) PlanSave(current, desired []Variable, force bool) (VariablePlan, error) {
	desired = s.qualify(desired)
	var plan VariablePlan
	var errs []error
	for i, variable := range desired {
		variable.Type = variable.kind()
		if err := variable.validate(); err != nil {
			errs = append(errs, err)
			continue
		}
		if lo.ContainsBy(desired[:i], variable.same) {
			errs = append(errs, fmt.Errorf("variable %s is given more than once", variable.Label()))
			continue
		}
		existing, found := lo.Find(current, variable.same)
		switch {
		case !found:
			plan.Changes = append(plan.Changes, variable)
		case existing.kind() != variable.kind():
			errs = append(errs, fmt.Errorf("variable %s is of type '%s', not '%s'; Cloud Manager changes no type, so delete it first", variable.Label(), existing.kind(), variable.kind()))
		case variable.Secret() && !force:
			plan.Kept = append(plan.Kept, existing)
		case variable.Secret() || existing.Value != variable.Value:
			plan.Changes = append(plan.Changes, variable)
		default:
			plan.Unchanged = append(plan.Unchanged, existing)
		}
	}
	if len(errs) > 0 {
		return VariablePlan{}, fmt.Errorf("nothing saved: %w", errors.Join(errs...))
	}
	return plan, nil
}

// PlanDelete deletes the named variables that exist; an absent one is unchanged, so deleting is safe to repeat.
func (s VariableScope) PlanDelete(current, named []Variable) VariablePlan {
	var plan VariablePlan
	for _, variable := range s.qualify(named) {
		if existing, found := lo.Find(current, variable.same); found {
			plan.Changes = append(plan.Changes, Variable{Name: existing.Name, Type: existing.kind(), Service: existing.Service})
		} else {
			plan.Unchanged = append(plan.Unchanged, variable)
		}
	}
	return plan
}

func variableUpdates(changes []Variable) []variableUpdate {
	return lo.Map(changes, func(v Variable, _ int) variableUpdate {
		return variableUpdate{Name: v.Name, Value: v.Value, Type: v.kind(), Service: v.Service}
	})
}

// RedactSecretValues hides the values of secret variables in a request body for the debug log; another body is returned as it is.
func RedactSecretValues(body string) string {
	var updates []map[string]any
	if !strings.Contains(body, VariableSecret) || json.Unmarshal([]byte(body), &updates) != nil {
		return body
	}
	for _, update := range updates {
		if update["type"] == VariableSecret && update["value"] != "" {
			update["value"] = "<redacted>"
		}
	}
	var redacted strings.Builder
	encoder := json.NewEncoder(&redacted)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(updates); err != nil {
		return "<redacted>"
	}
	return strings.TrimSuffix(redacted.String(), "\n")
}

// VariableSettings say how variables are awaited after a change.
type VariableSettings struct {
	Interval       time.Duration
	Pending        []string // a change is still being applied
	Failure        []string // a change failed
	Deleted        []string // a deletion is done, while the variable is still listed
	RequestTimeout time.Duration
}

// applied tells whether a change shows in the listed variable: a deletion once it is gone or deleted; any other change once
// it has left the pending statuses with the new value, as right after the change the old one may still be listed as settled
// (Adobe behavior cm-variable-apply-lag).
// A secret's value is never listed, so its status alone tells.
func (s VariableSettings) applied(change, listed Variable, found bool) bool {
	switch {
	case change.Value == "":
		return !found || lo.Contains(s.Deleted, listed.Status)
	case !found || lo.Contains(s.Pending, listed.Status):
		return false
	default:
		return change.Secret() || listed.Value == change.Value
	}
}

// VariableFailedError tells that Cloud Manager failed to apply a variable change.
type VariableFailedError struct {
	Variable Variable
}

func (e *VariableFailedError) Error() string {
	return fmt.Sprintf("variable %s has status '%s'; Cloud Manager did not apply the change", e.Variable.Label(), e.Variable.Status)
}

func (e *VariableFailedError) ExitStatus() string { return ExitStatusFailed }

// AwaitVariables polls variables until every change is applied. The status of the environment is no sign of it,
// as the environment may still be ready right after the change; read fails instead when the environment has failed.
func AwaitVariables(ctx context.Context, scope string, read func(context.Context) ([]Variable, error), changes []Variable, settings VariableSettings, timeout time.Duration) ([]Variable, error) {
	deadline := time.Now().Add(timeout)
	reported := -1
	var variables []Variable
	var readErr error
	for {
		readCtx, cancel := readContext(ctx, deadline, settings.RequestTimeout)
		current, err := read(readCtx)
		cancel()
		switch {
		case err == nil:
			variables, readErr = current, nil
			pending := 0
			for _, change := range changes {
				variable, found := lo.Find(current, change.same)
				if found && lo.Contains(settings.Failure, variable.Status) {
					return variables, &VariableFailedError{Variable: variable}
				}
				if !settings.applied(change, variable, found) {
					pending++
				}
			}
			if pending == 0 {
				log.Infof("%s > variable change(s) applied (%d)", scope, len(changes))
				return variables, nil
			}
			if pending != reported {
				log.Infof("%s > awaiting variable change(s), %d of %d pending", scope, pending, len(changes))
				reported = pending
			}
		case ctx.Err() != nil:
			return variables, fmt.Errorf("awaiting variables of %s interrupted", scope)
		case !Transient(err):
			return variables, err
		default:
			log.Warnf("%s > cannot read variables, trying again: %s", scope, err)
			readErr = err
		}
		if !time.Now().Before(deadline) {
			return variables, &AwaitTimeoutError{What: fmt.Sprintf("variable change(s) of %s applied", scope), Timeout: timeout, Cause: readErr}
		}
		if err := pause(ctx, min(settings.Interval, time.Until(deadline))); err != nil {
			return variables, fmt.Errorf("awaiting variables of %s interrupted", scope)
		}
	}
}

// EnvironmentHibernated is the status Cloud Manager gives a sleeping sandbox environment.
const EnvironmentHibernated = "hibernated"

// EnvironmentBusyError tells that an environment is busy with another change, so a CI job may try again later.
type EnvironmentBusyError struct {
	Environment Environment
}

func (e *EnvironmentBusyError) Error() string {
	return fmt.Sprintf("environment %s is %s and takes no variable change now; try again once it is ready, e.g. after 'aem cloudmanager environment await'", fmtx.Quote(e.Environment.Name), e.Environment.Status)
}

func (e *EnvironmentBusyError) ExitStatus() string { return ExitStatusBusy }

// CheckTakesVariables tells whether an environment takes a variable change now: it must have a ready status.
func CheckTakesVariables(environment Environment, settings EnvironmentSettings) error {
	switch {
	case lo.Contains(settings.Ready, environment.Status):
		return nil
	case lo.Contains(settings.Failure, environment.Status):
		return &EnvironmentFailedError{Environment: environment}
	case environment.Status == EnvironmentHibernated:
		return fmt.Errorf("environment %s is hibernated and takes no variable change; wake it in Cloud Manager or with 'aem instance dehibernate --await', then try again", fmtx.Quote(environment.Name))
	default:
		return &EnvironmentBusyError{Environment: environment}
	}
}

// VariableScope is the environment or pipeline whose variables are read and changed.
type VariableScope struct {
	Kind           string // 'environment' or 'pipeline'
	Name           string
	Links          Links
	Environment    *Environment // the environment, which must be ready to take a change; nil for a pipeline
	DefaultService string       // the service Cloud Manager gives a variable saved without one; empty when it means every service
}

// PipelineDefaultService is the step Cloud Manager gives a pipeline variable saved without a service, as its answers show
// (Adobe behavior cm-pipeline-variable-service).
const PipelineDefaultService = "build"

// qualify gives a variable without a service the one Cloud Manager would give it, so it is compared as Cloud Manager lists it.
func (s VariableScope) qualify(variables []Variable) []Variable {
	return lo.Map(variables, func(v Variable, _ int) Variable {
		v.Service = lo.CoalesceOrEmpty(v.Service, s.DefaultService)
		return v
	})
}

func (s VariableScope) String() string { return fmt.Sprintf("%s %s", s.Kind, fmtx.Quote(s.Name)) }
