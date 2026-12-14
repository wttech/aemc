package cm

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/common/fmtx"
)

// Statuses are the configured status sets of executions and their steps, so a status Adobe adds is judged by configuration, not by code.
type Statuses struct {
	Terminal, Success, Cancelled          []string
	StepWaiting, StepSuccess, StepFailure []string
	StepCancelled                         []string
}

// ExecutionSettings say how executions are awaited.
type ExecutionSettings struct {
	Interval  time.Duration
	Timeout   time.Duration
	StartSkew time.Duration
	Status    Statuses
}

// StatusNotStarted is the status of an execution or step that has not begun; Cloud Manager may also give an empty status
// while a step settles (Adobe behavior cm-step-status-empty).
const StatusNotStarted = "NOT_STARTED"

// NotStarted tells whether a status says that an execution or step has not begun.
func NotStarted(status string) bool {
	return status == "" || status == StatusNotStarted
}

func (s Statuses) known() []string {
	return append(append([]string{StatusNotStarted, "RUNNING", "CANCELLING", "ROLLING_BACK"}, s.Terminal...), s.StepWaiting...)
}

// AwaitOptions say what an execution is awaited for and how long.
type AwaitOptions struct {
	Until   ExecutionUntil
	Timeout time.Duration
	// Watch sees every state read, before it is evaluated; an error ends the wait.
	Watch func(Execution) error
}

// AwaitExecution polls an execution until what is awaited happens, the execution ends without it, the timeout passes or ctx is done.
// A failure to read that will repeat (e.g. 404) ends the wait at once; a passing one (network, 5xx) is retried until the timeout.
// The execution is followed by its ID, so another execution of the same pipeline is never mistaken for it.
func AwaitExecution(ctx context.Context, client *Client, pipeline Pipeline, execution Execution, settings ExecutionSettings, opts AwaitOptions) (*Execution, error) {
	interval := settings.Interval
	statuses := settings.Status
	deadline := time.Now().Add(opts.Timeout)
	reported := ""
	warned := map[string]bool{}
	current := &execution
	var readErr error
	for {
		if readErr == nil {
			// The state read is told before anything acts on it, e.g. a step waiting before it is advanced; an ended execution is told by the caller
			if progress := executionProgress(*current); progress != reported && !lo.Contains(statuses.Terminal, current.Status) {
				log.Infof("execution '%s' > %s", current.ID, progress)
				reported = progress
			}
			statuses.warnUnknown(*current, warned)
			if opts.Watch != nil {
				if err := opts.Watch(*current); err != nil {
					return current, err
				}
			}
			done, err := statuses.evaluate(*current, opts.Until)
			if err != nil || done {
				return current, err
			}
		}
		if !time.Now().Before(deadline) {
			return current, &AwaitTimeoutError{What: fmt.Sprintf("execution '%s' %s", current.ID, opts.Until), Timeout: opts.Timeout, Cause: readErr}
		}
		if err := pause(ctx, min(interval, time.Until(deadline))); err != nil {
			return current, &AwaitInterruptedError{ExecutionID: current.ID}
		}
		readCtx, cancel := readContext(ctx, deadline, client.RequestTimeout())
		refreshed, err := client.Execution(readCtx, pipeline, current.ID)
		cancel()
		switch {
		case err == nil:
			current, readErr = refreshed, nil
		case ctx.Err() != nil:
			return current, &AwaitInterruptedError{ExecutionID: current.ID}
		case !Transient(err):
			return current, fmt.Errorf("cannot read execution '%s': %w", current.ID, err)
		default:
			log.Warnf("execution '%s' > cannot read it, trying again: %s", current.ID, err)
			readErr = err
		}
	}
}

// StepRunning tells whether the step of the given ID has started and not ended yet.
func (s Statuses) StepRunning(execution Execution, stepID string) bool {
	step, ok := lo.Find(execution.Steps(), func(step StepState) bool { return step.ID == stepID })
	if !ok || NotStarted(step.Status) {
		return ok && !s.over(execution)
	}
	return !lo.Contains(s.StepSuccess, step.Status) && !lo.Contains(s.StepFailure, step.Status) && !s.over(execution)
}

// warnUnknown logs once each status no configured set knows; an empty status, which Cloud Manager gives while a step settles, is not one.
func (s Statuses) warnUnknown(execution Execution, warned map[string]bool) {
	statuses := append([]string{execution.Status}, lo.Map(execution.Steps(), func(step StepState, _ int) string { return step.Status })...)
	for _, status := range statuses {
		if status == "" || warned[status] || lo.Contains(s.known(), status) || lo.Contains(s.StepSuccess, status) || lo.Contains(s.StepFailure, status) {
			continue
		}
		log.Warnf("execution '%s' > unknown status '%s'; judged by 'cm.execution.status.*' and 'cm.execution.step.status.*'", execution.ID, status)
		warned[status] = true
	}
}

// AwaitStart polls a pipeline until it runs an execution, e.g. one its git trigger starts after a push.
func AwaitStart(ctx context.Context, client *Client, pipeline Pipeline, settings ExecutionSettings, timeout time.Duration) (*Execution, error) {
	interval := settings.Interval
	deadline := time.Now().Add(timeout)
	log.Infof("pipeline %s > awaiting an execution to start", fmtx.Quote(pipeline.Name))
	var readErr error
	for {
		readCtx, cancel := readContext(ctx, deadline, client.RequestTimeout())
		current, err := client.CurrentExecution(readCtx, pipeline)
		cancel()
		switch {
		case err == nil && current != nil:
			log.Infof("pipeline %s > execution '%s' started (trigger %s)", fmtx.Quote(pipeline.Name), current.ID, current.Trigger)
			return current, nil
		case err == nil:
			readErr = nil
		case ctx.Err() != nil:
			return nil, fmt.Errorf("awaiting pipeline %s to start interrupted", fmtx.Quote(pipeline.Name))
		case !Transient(err):
			return nil, err
		default:
			log.Warnf("pipeline %s > cannot read its execution, trying again: %s", fmtx.Quote(pipeline.Name), err)
			readErr = err
		}
		if !time.Now().Before(deadline) {
			return nil, &AwaitTimeoutError{What: fmt.Sprintf("pipeline %s start", fmtx.Quote(pipeline.Name)), Timeout: timeout, Cause: readErr}
		}
		if err := pause(ctx, min(interval, time.Until(deadline))); err != nil {
			return nil, fmt.Errorf("awaiting pipeline %s to start interrupted", fmtx.Quote(pipeline.Name))
		}
	}
}

// readContext bounds a read during a wait by the wait's deadline, so retries of the read do not stretch the wait;
// a read near the deadline still gets the time of one request.
func readContext(ctx context.Context, deadline time.Time, requestTimeout time.Duration) (context.Context, context.CancelFunc) {
	if least := time.Now().Add(requestTimeout); least.After(deadline) {
		deadline = least
	}
	return context.WithDeadline(ctx, deadline)
}

// pause waits for the duration, or less when ctx is done.
func pause(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// evaluate tells whether what is awaited happened, or fails when it can no longer happen.
func (s Statuses) evaluate(execution Execution, until ExecutionUntil) (bool, error) {
	ended := lo.Contains(s.Terminal, execution.Status)
	switch until.Mode {
	case UntilFinished:
		if ended {
			return s.ended(execution, lo.Contains(s.Success, execution.Status), until)
		}
		return false, nil
	case UntilWaiting:
		if lo.SomeBy(execution.Steps(), func(step StepState) bool { return lo.Contains(s.StepWaiting, step.Status) }) {
			return true, nil
		}
	case UntilStep, UntilStepFinished:
		step, err := selectStep(execution, until.Step)
		if err != nil {
			return false, err
		}
		if step != nil {
			if lo.Contains(s.StepFailure, step.Status) {
				return false, s.endedError(execution, step, until)
			}
			if until.Mode == UntilStep && (lo.Contains(s.StepWaiting, step.Status) || lo.Contains(s.StepSuccess, step.Status)) {
				// a step that finished has passed what was awaited, e.g. an approval given before a retried job looks
				return true, nil
			}
			if until.Mode == UntilStepFinished && lo.Contains(s.StepSuccess, step.Status) {
				return true, nil
			}
		}
	case UntilDeployCommand:
		if passed, step := deployCommandPassed(execution, until, s.StepSuccess); passed {
			return true, nil
		} else if step != nil && lo.Contains(s.StepFailure, step.Status) {
			return false, s.endedError(execution, step, until)
		}
	}
	if ended {
		return s.ended(execution, false, until)
	}
	return false, nil
}

func (s Statuses) ended(execution Execution, met bool, until ExecutionUntil) (bool, error) {
	if met {
		return true, nil
	}
	failed, _ := lo.Find(execution.Steps(), func(step StepState) bool { return lo.Contains(s.StepFailure, step.Status) })
	var step *StepState
	if failed.Status != "" {
		step = &failed
	}
	return false, s.endedError(execution, step, until)
}

// endedError tells that the execution ended, or a step failed, without what was awaited; cancelled when the execution
// or the step was, whichever the read caught first.
func (s Statuses) endedError(execution Execution, step *StepState, until ExecutionUntil) *ExecutionEndedError {
	cancelled := lo.Contains(s.Cancelled, execution.Status) || (step != nil && lo.Contains(s.StepCancelled, step.Status))
	return &ExecutionEndedError{Execution: execution, Cancelled: cancelled, Step: step, Awaited: until}
}

// FindStep finds the selected step of an execution; an error when it has none or the selector is ambiguous.
func FindStep(execution Execution, selector StepSelector) (*StepState, error) {
	step, err := selectStep(execution, selector)
	if err == nil && step == nil {
		err = fmt.Errorf("execution '%s' has no step '%s'; its steps: %s", execution.ID, selector, stepLabels(execution.Steps()))
	}
	return step, err
}

// selectStep finds the step of an action, optionally on an environment type; nil when the execution has no such step yet.
func selectStep(execution Execution, selector StepSelector) (*StepState, error) {
	matching := lo.Filter(execution.Steps(), func(step StepState, _ int) bool { return selector.Matches(step) })
	switch len(matching) {
	case 0:
		return nil, nil
	case 1:
		return &matching[0], nil
	default:
		types := lo.Uniq(lo.Map(matching, func(step StepState, _ int) string { return step.EnvironmentType }))
		return nil, fmt.Errorf("step '%s' is ambiguous in execution '%s'; add an environment type, one of: %s", selector, execution.ID, strings.Join(types, ", "))
	}
}

// deployCommandPassed tells whether the AMS deploy command has passed: a later command is current, or its step has finished.
// It also holds when the command passed before polling began.
func deployCommandPassed(execution Execution, until ExecutionUntil, stepSuccess []string) (bool, *StepState) {
	for _, step := range execution.Steps() {
		command, ok := lo.Find(step.Details.DeployCommands, func(c DeployCommand) bool {
			return c.Type == until.CommandType && c.Instance == until.CommandInstance
		})
		if !ok {
			continue
		}
		if lo.Contains(stepSuccess, step.Status) {
			return true, &step
		}
		current := step.Details.CurrentDeployCommandID.Int()
		return current > command.ID.Int(), &step
	}
	return false, nil
}

func executionProgress(execution Execution) string {
	running, ok := lo.Find(execution.Steps(), func(step StepState) bool {
		return step.Status != StatusNotStarted && step.Status != "FINISHED"
	})
	if !ok {
		return fmt.Sprintf("status '%s'", execution.Status)
	}
	progress := fmt.Sprintf("status '%s', step '%s' is '%s'", execution.Status, running.Label(), running.Status)
	if current := running.Details.CurrentDeployCommandID; current != "" {
		if command, found := lo.Find(running.Details.DeployCommands, func(c DeployCommand) bool { return c.ID == current }); found {
			progress += fmt.Sprintf(", deploy command '%s:%s'", command.Type, command.Instance)
		}
	}
	return progress
}
