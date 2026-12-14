package pkg_test

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg/cm"
)

func TestCloudManagerExecutionReport(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, nil)
	report := f.manager.ExecutionReport(context.Background(), f.client, *f.program, *f.pipeline, fixtureExecution(t, "quality-waiting"))

	assert.Contains(t, report.Markdown(), "| coverage | important | 55 | GTE 60 | failed |")
	text := report.MarshalText()
	assert.Contains(t, text, "STEP", "the terminal shows tables")
	assert.True(t, strings.HasPrefix(text, "steps\n"), "no blank lines before the first table")
	assert.NotContains(t, text, "\n\n\n", "one blank line between tables")
	assert.Regexp(t, `coverage\s+\|\s+important\s+\|\s+55\s+\|\s+GTE 60\s+\|\s+failed`, text)
	assert.NotContains(t, text, report.URL, "the link is an output field of its own, as in every execution command")
	data, err := json.Marshal(report)
	require.NoError(t, err)
	var fields map[string]any
	require.NoError(t, json.Unmarshal(data, &fields))
	assert.ElementsMatch(t, []string{"pipeline", "metrics"}, lo.Keys(fields), "the execution and its link are output fields of their own")
	data, err = report.JUnit(f.manager.ExecutionSettings().Status)
	require.NoError(t, err)
	var suites struct {
		Suites []struct {
			Tests    int `xml:"tests,attr"`
			Failures int `xml:"failures,attr"`
			Skipped  int `xml:"skipped,attr"`
			Cases    []struct {
				Name    string    `xml:"name,attr"`
				Failure *struct{} `xml:"failure"`
			} `xml:"testcase"`
		} `xml:"testsuite"`
	}
	require.NoError(t, xml.Unmarshal(data, &suites))
	suite := suites.Suites[0]
	assert.Equal(t, 7, suite.Tests, "a test case per step and per metric")
	assert.Equal(t, 1, suite.Failures, "only the failed important metric fails; a failed informational one only informs")
	assert.Equal(t, 2, suite.Skipped, "steps that did not run are skipped")
}

func TestCloudManagerStepLog(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, nil)
	storage := "/storage/build.log"
	f.fake.mu.Lock()
	f.fake.replies = map[string][]cmReply{
		"GET " + cmStepPath("2") + "/logs": {{status: http.StatusOK, body: `{"redirect": "` + f.fake.server.URL + storage + `?sig=secret"}`}},
		"GET " + storage:                   {{status: http.StatusPartialContent, body: "line 1\n"}, {status: http.StatusPartialContent, body: "line 2\n"}, {status: http.StatusRequestedRangeNotSatisfiable}},
		"GET " + cmExecutionPath + "/500":  executionReplies("building", "finished"),
	}
	f.fake.mu.Unlock()
	ctx := context.Background()
	execution := fixtureExecution(t, "building")
	step, err := cm.FindStep(execution, *step(t, "build"))
	require.NoError(t, err)

	var out bytes.Buffer
	address := func(ctx context.Context) (string, error) { return f.client.StepLogURL(ctx, *step, "") }
	_, err = f.manager.LogReader().Follow(ctx, address, &out, func(ctx context.Context) (bool, error) {
		return f.manager.StepRunning(ctx, f.client, *f.pipeline, execution, *step)
	})
	require.NoError(t, err)
	assert.Equal(t, "line 1\nline 2\n", out.String(), "the log is followed while the step runs, then read once more")

	f.fake.mu.Lock()
	defer f.fake.mu.Unlock()
	var reads []*http.Request
	for _, r := range f.fake.requests {
		if strings.HasPrefix(r.URL.Path, "/storage/") {
			reads = append(reads, r)
		}
	}
	require.Len(t, reads, 2)
	assert.Equal(t, "bytes=7-", reads[1].Header.Get("Range"), "only what was added is read")
	for _, r := range reads {
		assert.Empty(t, r.Header.Get("Authorization"), "the credentials are never sent to the log storage")
		assert.Empty(t, r.Header.Get("x-api-key"))
	}
}

func TestCloudManagerFailedStepLog(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, nil)
	f.fake.mu.Lock()
	f.fake.replies = map[string][]cmReply{
		"GET " + cmStepPath("3") + "/logs": {{status: http.StatusOK, body: `{"redirect": "` + f.fake.server.URL + `/storage/deploy.log"}`}},
		"GET /storage/deploy.log":          {{status: http.StatusOK, body: "one\ntwo\nthree\n"}},
	}
	f.fake.mu.Unlock()

	_, err := f.await(t, fixtureExecution(t, "failed"), "finished", time.Minute)
	step, tail, logErr := f.manager.FailedStepLog(context.Background(), f.client, err)
	require.NoError(t, logErr)
	assert.Equal(t, "deploy:dev", step.Label())
	assert.Equal(t, []string{"one", "two", "three"}, tail)

	step, _, _ = f.manager.FailedStepLog(context.Background(), f.client, &cm.AwaitTimeoutError{})
	assert.Nil(t, step, "only a failed step has a log to show")
}

func TestCloudManagerReportSettlingStep(t *testing.T) {
	t.Parallel()
	f := newCMFixture(t, nil)
	report := f.manager.ExecutionReport(context.Background(), f.client, *f.program, *f.pipeline, fixtureExecution(t, "settling"))
	data, err := report.JUnit(f.manager.ExecutionSettings().Status)
	require.NoError(t, err)
	var suites struct {
		Suites []struct {
			Skipped int `xml:"skipped,attr"`
		} `xml:"testsuite"`
	}
	require.NoError(t, xml.Unmarshal(data, &suites))
	assert.Equal(t, 1, suites.Suites[0].Skipped, "a step whose status is empty while it settles has not run")
}
