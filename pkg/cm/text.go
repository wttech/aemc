package cm

import (
	"fmt"

	"github.com/wttech/aemc/pkg/common/fmtx"
)

// Label names a step as '--until' selects it: '<action>[:<environmentType>]'.
func (s StepState) Label() string {
	return StepSelector{Action: s.Action, EnvironmentType: s.EnvironmentType}.String()
}

// One line per item in text output; JSON and YAML carry every field.

func (p Program) MarshalText() string {
	text := fmt.Sprintf("program %s (%s)", fmtx.Quote(p.Name), p.ID)
	if p.Type != "" {
		text += ", type " + p.Type
	}
	return text + ", status " + p.Status
}

func (e Environment) MarshalText() string {
	return fmt.Sprintf("environment %s (%s), type %s, status %s", fmtx.Quote(e.Name), e.ID, e.Type, e.Status)
}

func (p Pipeline) MarshalText() string {
	text := fmt.Sprintf("pipeline %s (%s), status %s, trigger %s", fmtx.Quote(p.Name), p.ID, p.Status, p.Trigger)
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
		text += fmt.Sprintf(", environment %s", fmtx.Quote(s.Environment))
	}
	return text
}

func (m Metric) MarshalText() string {
	return fmt.Sprintf("metric '%s' (%s): %s, expected %s %s, %s", m.KPI, m.Severity, m.ActualValue, m.Comparator, m.ExpectedValue, metricResult(m))
}

func (r Repository) MarshalText() string {
	return fmt.Sprintf("repository %s (%s), type %s, url '%s'", fmtx.Quote(r.Name), r.ID, r.Type, r.RepositoryURL)
}

func (p Publication) MarshalText() string {
	text := fmt.Sprintf("repository %s branch '%s', commit '%s', mode %s, files %d", fmtx.Quote(p.Repository), p.Branch, p.Commit, p.Mode, p.Files)
	if p.Previous != "" {
		text += fmt.Sprintf(", previous '%s'", p.Previous)
	}
	if p.SourceCommit != "" {
		text += fmt.Sprintf(", source '%s'", p.SourceCommit)
	}
	if p.Dirty {
		text += ", source changed"
	}
	return text
}

func (v Variable) MarshalText() string {
	text := fmt.Sprintf("variable '%s'", v.Name)
	if v.Service != "" {
		text += ", service " + v.Service
	}
	if v.Secret() {
		text += ", secret"
	} else {
		text += fmt.Sprintf(", value '%s'", v.Value)
	}
	if v.Status != "" {
		text += ", status " + v.Status
	}
	return text
}
