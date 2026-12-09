package cloudmanager

import (
	"fmt"
	"strings"
)

// Label names a step as '--until' selects it: '<action>[:<environmentType>]'.
func (s StepState) Label() string {
	return strings.TrimSuffix(s.Action+":"+s.EnvironmentType, ":")
}

// One line per item in text output; JSON and YAML carry every field.

func (p Program) MarshalText() string {
	text := fmt.Sprintf("program '%s' (%s)", p.Name, p.ID)
	if p.Type != "" {
		text += ", type " + p.Type
	}
	return text + ", status " + p.Status
}

func (e Environment) MarshalText() string {
	return fmt.Sprintf("environment '%s' (%s), type %s, status %s", e.Name, e.ID, e.Type, e.Status)
}

func (p Pipeline) MarshalText() string {
	text := fmt.Sprintf("pipeline '%s' (%s), status %s, trigger %s", p.Name, p.ID, p.Status, p.Trigger)
	if ref := p.Ref(); ref != "" {
		text += fmt.Sprintf(", ref '%s'", ref)
	}
	return text
}

func (e Execution) MarshalText() string {
	text := fmt.Sprintf("execution '%s', status %s, trigger %s", e.ID, e.Status, e.Trigger)
	if e.CreatedAt != "" {
		text += ", created " + e.CreatedAt
	}
	if e.FinishedAt != "" {
		text += ", finished " + e.FinishedAt
	}
	return text
}

func (s StepState) MarshalText() string {
	text := fmt.Sprintf("step '%s', status %s", s.Label(), s.Status)
	if s.Environment != "" {
		text += fmt.Sprintf(", environment '%s'", s.Environment)
	}
	return text
}
