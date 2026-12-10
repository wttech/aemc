package cm

import (
	"context"
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/common/fmtx"
)

// ExecutionReport is what CI shows of an execution: its steps and the quality-gate metrics of each step that has them.
// The execution and its link are output fields of their own, so the report leaves them out of JSON and YAML.
type ExecutionReport struct {
	Pipeline  string              `json:"pipeline" yaml:"pipeline"`
	Execution Execution           `json:"-" yaml:"-"`
	URL       string              `json:"-" yaml:"-"`
	Metrics   map[string][]Metric `json:"metrics,omitempty" yaml:"metrics,omitempty"` // by step ID
}

// Markdown is the report as a CI job summary, e.g. for '$GITHUB_STEP_SUMMARY'.
func (r ExecutionReport) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "### Pipeline '%s' execution %s: %s\n\n", cell(r.Pipeline), r.Execution.ID, r.Execution.Status)
	if r.URL != "" {
		fmt.Fprintf(&b, "[See it in Cloud Manager](%s)\n\n", r.URL)
	}
	b.WriteString("| Step | Status | Started | Duration |\n|---|---|---|---|\n")
	for _, step := range r.Execution.Steps() {
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", cell(step.Label()), cell(lo.CoalesceOrEmpty(step.Status, "-")), cell(lo.CoalesceOrEmpty(step.StartedAt, "-")), lo.CoalesceOrEmpty(formatDuration(step.Duration()), "-"))
	}
	for _, step := range r.Execution.Steps() {
		metrics := r.Metrics[step.ID]
		if len(metrics) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n#### Step '%s' metrics\n\n| Metric | Severity | Actual | Expected | Result |\n|---|---|---|---|---|\n", cell(step.Label()))
		for _, m := range metrics {
			fmt.Fprintf(&b, "| %s | %s | %s | %s %s | %s |\n", cell(m.KPI), cell(m.Severity), cell(m.ActualValue.String()), cell(m.Comparator), cell(m.ExpectedValue.String()), metricResult(m))
		}
	}
	return b.String()
}

// MarshalText is the report as tables, for the terminal; the execution and its link are output fields of their own, as
// in every execution command. Markdown is the same report for a CI job summary.
func (r ExecutionReport) MarshalText() string {
	steps := lo.Map(r.Execution.Steps(), func(step StepState, _ int) map[string]any {
		return map[string]any{"step": step.Label(), "status": lo.CoalesceOrEmpty(step.Status, "-"), "started": lo.CoalesceOrEmpty(formatTime(step.StartedAt), "-"), "duration": lo.CoalesceOrEmpty(formatDuration(step.Duration()), "-")}
	})
	tables := []string{fmtx.TblRows("steps", false, []string{"step", "status", "started", "duration"}, steps)}
	for _, step := range r.Execution.Steps() {
		metrics := lo.Map(r.Metrics[step.ID], func(m Metric, _ int) map[string]any {
			return map[string]any{"metric": m.KPI, "severity": m.Severity, "actual": m.ActualValue.String(), "expected": m.Comparator + " " + m.ExpectedValue.String(), "result": metricResult(m)}
		})
		if len(metrics) > 0 {
			tables = append(tables, fmtx.TblRows(fmt.Sprintf("step '%s' metrics", step.Label()), false, []string{"metric", "severity", "actual", "expected", "result"}, metrics))
		}
	}
	// one blank line between tables, none around them, as the output field adds its own spacing
	return strings.Join(lo.Map(tables, func(table string, _ int) string { return strings.Trim(table, "\n") }), "\n\n")
}

// formatTime shows a time Cloud Manager gives in the local zone, as log timestamps are; a time it cannot parse is shown as given.
func formatTime(value string) string {
	parsed, err := time.Parse(timeLayout, value)
	if err != nil {
		return value
	}
	return parsed.Local().Format(time.DateTime)
}

// JUnit is the report as a JUnit XML test report, which CI systems show as tests: a test case per step and per metric.
// A failed step, and a failed metric that is not informational nor overridden, is a failure; a step that did not run is skipped.
func (r ExecutionReport) JUnit(statuses Statuses) ([]byte, error) {
	suite := junitSuite{Name: fmt.Sprintf("Cloud Manager pipeline %s execution %s", fmtx.Quote(r.Pipeline), r.Execution.ID)}
	if created := r.Execution.CreatedTime(); !created.IsZero() {
		suite.Timestamp = created.UTC().Format("2006-01-02T15:04:05") // ISO 8601 without a zone, as the JUnit schema expects
	}
	class := "cloudmanager." + r.Pipeline
	for _, step := range r.Execution.Steps() {
		test := junitCase{Class: class, Name: step.Label(), Time: step.Duration().Seconds()}
		switch {
		case lo.Contains(statuses.StepFailure, step.Status):
			test.Failure = &junitFailure{Message: fmt.Sprintf("step '%s' is '%s'", step.Label(), step.Status)}
		case NotStarted(step.Status):
			test.Skipped = &junitSkipped{Message: "step did not run"}
		}
		suite.add(test)
		for _, m := range r.Metrics[step.ID] {
			test := junitCase{Class: class + "." + step.Label(), Name: m.KPI, Output: fmt.Sprintf("%s: %s %s %s", m.Severity, m.ActualValue, m.Comparator, m.ExpectedValue)}
			if m.Failed() {
				test.Failure = &junitFailure{Message: fmt.Sprintf("metric '%s' is %s, expected %s %s", m.KPI, m.ActualValue, m.Comparator, m.ExpectedValue)}
			}
			suite.add(test)
		}
	}
	data, err := xml.MarshalIndent(junitSuites{Suites: []junitSuite{suite}}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), append(data, '\n')...), nil
}

// cell escapes a value for a Markdown table cell.
func cell(value string) string {
	return strings.NewReplacer("|", "\\|", "\n", " ").Replace(value)
}

func metricResult(m Metric) string {
	switch {
	case m.Passed:
		return "passed"
	case m.Override:
		return "overridden"
	default:
		return "failed"
	}
}

// Duration is how long the step ran; zero while it runs or when Cloud Manager gave no parsable times.
func (s StepState) Duration() time.Duration {
	started, err1 := time.Parse(timeLayout, s.StartedAt)
	finished, err2 := time.Parse(timeLayout, s.FinishedAt)
	if err1 != nil || err2 != nil || finished.Before(started) {
		return 0
	}
	return finished.Sub(started)
}

func formatDuration(d time.Duration) string {
	if d == 0 {
		return ""
	}
	return d.Round(time.Second).String()
}

type junitSuites struct {
	XMLName xml.Name     `xml:"testsuites"`
	Suites  []junitSuite `xml:"testsuite"`
}

type junitSuite struct {
	Name      string      `xml:"name,attr"`
	Tests     int         `xml:"tests,attr"`
	Failures  int         `xml:"failures,attr"`
	Skipped   int         `xml:"skipped,attr"`
	Time      float64     `xml:"time,attr"`
	Timestamp string      `xml:"timestamp,attr,omitempty"`
	Cases     []junitCase `xml:"testcase"`
}

func (s *junitSuite) add(test junitCase) {
	s.Cases = append(s.Cases, test)
	s.Tests++
	s.Time += test.Time
	if test.Failure != nil {
		s.Failures++
	}
	if test.Skipped != nil {
		s.Skipped++
	}
}

type junitCase struct {
	Class   string        `xml:"classname,attr"`
	Name    string        `xml:"name,attr"`
	Time    float64       `xml:"time,attr"`
	Failure *junitFailure `xml:"failure,omitempty"`
	Skipped *junitSkipped `xml:"skipped,omitempty"`
	Output  string        `xml:"system-out,omitempty"`
}

type junitFailure struct {
	Message string `xml:"message,attr"`
}

type junitSkipped struct {
	Message string `xml:"message,attr"`
}

// NewExecutionReport reads the metrics of every step that has them; a step whose metrics cannot be read is reported without them.
func NewExecutionReport(ctx context.Context, client *Client, pipeline Pipeline, execution Execution, url string) ExecutionReport {
	report := ExecutionReport{Pipeline: pipeline.Name, Execution: execution, URL: url, Metrics: map[string][]Metric{}}
	for _, step := range execution.Steps() {
		if _, ok := step.Links[client.Rel(relMetrics)]; !ok {
			continue
		}
		metrics, err := client.StepMetrics(ctx, step)
		if err != nil {
			log.Warnf("execution '%s' > cannot read metrics of step '%s': %s", execution.ID, step.Label(), err)
			continue
		}
		report.Metrics[step.ID] = metrics.Metrics
	}
	return report
}
