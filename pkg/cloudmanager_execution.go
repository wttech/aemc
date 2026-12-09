package pkg

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/cloudmanager"
)

// Exit statuses of Cloud Manager commands, beyond success and a plain error; the CLI maps them to exit codes.
const (
	ExitStatusFailed    = "failed"
	ExitStatusCancelled = "cancelled"
	ExitStatusTimeout   = "timeout"
	ExitStatusBusy      = "busy"
)

// ExitStatusError is an error with a machine-readable status, so a pipeline can tell a failed release from a timeout or a busy pipeline.
type ExitStatusError interface {
	error
	ExitStatus() string
}

// ExecutionEndedError tells that an execution ended without meeting what was awaited.
type ExecutionEndedError struct {
	Execution cloudmanager.Execution
	Cancelled bool
	Step      *cloudmanager.StepState // the step that failed, when known
	Awaited   ExecutionUntil
}

func (e *ExecutionEndedError) Error() string {
	message := fmt.Sprintf("execution '%s' ended with status '%s'", e.Execution.ID, e.Execution.Status)
	if e.Awaited.Mode != "" && e.Awaited.Mode != UntilFinished {
		message += fmt.Sprintf(" without reaching '%s'", e.Awaited)
	}
	if e.Step != nil {
		message += fmt.Sprintf("; step '%s' is '%s'", e.Step.Label(), e.Step.Status)
	}
	return message
}

func (e *ExecutionEndedError) ExitStatus() string {
	return lo.Ternary(e.Cancelled, ExitStatusCancelled, ExitStatusFailed)
}

// AwaitTimeoutError tells that a wait ran out of time.
type AwaitTimeoutError struct {
	What    string
	Timeout time.Duration
	Cause   error // the last failure to read the state, when reading failed until the end
}

func (e *AwaitTimeoutError) Error() string {
	message := fmt.Sprintf("%s not reached within %s", e.What, e.Timeout)
	if e.Cause != nil {
		message += fmt.Sprintf("; last attempt to read the state failed: %s", e.Cause)
	}
	return message
}

func (e *AwaitTimeoutError) Unwrap() error { return e.Cause }

// AwaitInterruptedError tells that a wait was stopped, e.g. by a cancelled CI job; the execution goes on in Cloud Manager.
type AwaitInterruptedError struct {
	ExecutionID string
}

func (e *AwaitInterruptedError) Error() string {
	return fmt.Sprintf("awaiting execution '%s' interrupted; it keeps running in Cloud Manager, follow it again with 'aem cloudmanager execution await --execution %s'", e.ExecutionID, e.ExecutionID)
}

func (e *AwaitTimeoutError) ExitStatus() string { return ExitStatusTimeout }

// PipelineBusyError tells that a pipeline already runs an execution, and why it is not followed.
type PipelineBusyError struct {
	Pipeline  string
	Execution *cloudmanager.Execution
	Reason    string
}

func (e *PipelineBusyError) Error() string {
	message := fmt.Sprintf("pipeline '%s' is busy", e.Pipeline)
	if e.Execution != nil {
		message += fmt.Sprintf(" with execution '%s' (%s)", e.Execution.ID, e.Execution.Status)
	}
	if e.Reason != "" {
		return message + ", not followed as " + e.Reason
	}
	return message + "; use '--if-busy attach-own' to follow it when these credentials started it, or '--if-busy attach' in any case"
}

func (e *PipelineBusyError) ExitStatus() string { return ExitStatusBusy }

// Until modes of awaiting an execution.
const (
	UntilFinished      = "finished"
	UntilWaiting       = "waiting"
	UntilStep          = "step"
	UntilStepFinished  = "step-finished"
	UntilDeployCommand = "deploy-command"
)

// ExecutionUntil is what an execution is awaited for, parsed from '--until'.
type ExecutionUntil struct {
	Mode string
	// Action and EnvironmentType select a step, e.g. 'deploy:stage'.
	Action          string
	EnvironmentType string
	// CommandType and CommandInstance select an AMS deploy command, e.g. 'detach:dispatcher2'.
	CommandType     string
	CommandInstance string
}

// ParseExecutionUntil reads 'finished', 'waiting', 'step=<action>[:<environmentType>]', 'step-finished=…' or 'deploy-command=<type>:<instance>'.
func ParseExecutionUntil(value string) (ExecutionUntil, error) {
	mode, selector, _ := strings.Cut(value, "=")
	switch mode {
	case UntilFinished, UntilWaiting:
		if selector != "" {
			return ExecutionUntil{}, fmt.Errorf("'--until %s' takes no selector", mode)
		}
		return ExecutionUntil{Mode: mode}, nil
	case UntilStep, UntilStepFinished:
		action, environmentType, _ := strings.Cut(selector, ":")
		if action == "" {
			return ExecutionUntil{}, fmt.Errorf("'--until %s=<action>[:<environmentType>]' needs a step action, e.g. 'deploy:stage'", mode)
		}
		return ExecutionUntil{Mode: mode, Action: action, EnvironmentType: environmentType}, nil
	case UntilDeployCommand:
		commandType, instance, ok := strings.Cut(selector, ":")
		if !ok || commandType == "" || instance == "" {
			return ExecutionUntil{}, fmt.Errorf("'--until %s=<type>:<instance>' needs a command type and instance, e.g. 'detach:dispatcher2'", mode)
		}
		return ExecutionUntil{Mode: mode, CommandType: commandType, CommandInstance: instance}, nil
	default:
		return ExecutionUntil{}, fmt.Errorf("'--until' must be one of: %s, %s, %s=<step>, %s=<step>, %s=<type>:<instance>", UntilFinished, UntilWaiting, UntilStep, UntilStepFinished, UntilDeployCommand)
	}
}

func (u ExecutionUntil) String() string {
	switch u.Mode {
	case UntilStep, UntilStepFinished:
		return u.Mode + "=" + strings.TrimSuffix(u.Action+":"+u.EnvironmentType, ":")
	case UntilDeployCommand:
		return u.Mode + "=" + u.CommandType + ":" + u.CommandInstance
	default:
		return u.Mode
	}
}

// executionStatuses are the configured status sets, so a status Adobe adds is judged by configuration, not by code.
type executionStatuses struct {
	terminal, success, cancelled          []string
	stepWaiting, stepSuccess, stepFailure []string
	stepCancelled                         []string
	known                                 []string
}

func (cm *CloudManager) statuses() executionStatuses {
	cv := cm.aem.config.Values()
	s := executionStatuses{
		terminal:    cv.GetStringSlice("cloudmanager.execution.status.terminal"),
		success:     cv.GetStringSlice("cloudmanager.execution.status.success"),
		cancelled:   cv.GetStringSlice("cloudmanager.execution.status.cancelled"),
		stepWaiting: cv.GetStringSlice("cloudmanager.step.status.waiting"),
		stepSuccess: cv.GetStringSlice("cloudmanager.step.status.success"),
		stepFailure: cv.GetStringSlice("cloudmanager.step.status.failure"),

		stepCancelled: cv.GetStringSlice("cloudmanager.step.status.cancelled"),
	}
	s.known = append(append([]string{"NOT_STARTED", "RUNNING", "CANCELLING", "ROLLING_BACK"}, s.terminal...), s.stepWaiting...)
	return s
}

// AwaitOptions say what an execution is awaited for and how long.
type AwaitOptions struct {
	Until   ExecutionUntil
	Timeout time.Duration
	// Watch sees every state read, before it is evaluated; an error ends the wait.
	Watch func(cloudmanager.Execution) error
}

// AwaitExecution polls an execution until what is awaited happens, the execution ends without it, the timeout passes or ctx is done.
// A failure to read that will repeat (e.g. 404) ends the wait at once; a passing one (network, 5xx) is retried until the timeout.
// The execution is followed by its ID, so another execution of the same pipeline is never mistaken for it.
func (cm *CloudManager) AwaitExecution(ctx context.Context, client *cloudmanager.Client, pipeline cloudmanager.Pipeline, execution cloudmanager.Execution, opts AwaitOptions) (*cloudmanager.Execution, error) {
	interval := cm.aem.config.Values().GetDuration("cloudmanager.execution.interval")
	statuses := cm.statuses()
	deadline := time.Now().Add(opts.Timeout)
	reported := ""
	warned := map[string]bool{}
	current := &execution
	var readErr error
	for {
		if readErr == nil {
			if opts.Watch != nil {
				if err := opts.Watch(*current); err != nil {
					return current, err
				}
			}
			done, err := statuses.evaluate(*current, opts.Until)
			if err != nil || done {
				return current, err
			}
			if progress := executionProgress(*current); progress != reported {
				log.Infof("execution '%s' > %s", current.ID, progress)
				reported = progress
			}
			statuses.warnUnknown(*current, warned)
		}
		if !time.Now().Before(deadline) {
			return current, &AwaitTimeoutError{What: fmt.Sprintf("execution '%s' %s", current.ID, opts.Until), Timeout: opts.Timeout, Cause: readErr}
		}
		if err := pause(ctx, min(interval, time.Until(deadline))); err != nil {
			return current, &AwaitInterruptedError{ExecutionID: current.ID}
		}
		readCtx, cancel := cm.readContext(ctx, deadline)
		refreshed, err := client.Execution(readCtx, pipeline, current.ID)
		cancel()
		switch {
		case err == nil:
			current, readErr = refreshed, nil
		case ctx.Err() != nil:
			return current, &AwaitInterruptedError{ExecutionID: current.ID}
		case !cloudmanager.Transient(err):
			return current, fmt.Errorf("cannot read execution '%s': %w", current.ID, err)
		default:
			log.Warnf("execution '%s' > cannot read it, trying again: %s", current.ID, err)
			readErr = err
		}
	}
}

// warnUnknown logs once each status no configured set knows; an empty status, which Cloud Manager gives while a step settles, is not one.
func (s executionStatuses) warnUnknown(execution cloudmanager.Execution, warned map[string]bool) {
	statuses := append([]string{execution.Status}, lo.Map(execution.Steps(), func(step cloudmanager.StepState, _ int) string { return step.Status })...)
	for _, status := range statuses {
		if status == "" || warned[status] || lo.Contains(s.known, status) || lo.Contains(s.stepSuccess, status) || lo.Contains(s.stepFailure, status) {
			continue
		}
		log.Warnf("execution '%s' > unknown status '%s'; judged by 'cloudmanager.execution.status.*' and 'cloudmanager.step.status.*'", execution.ID, status)
		warned[status] = true
	}
}

// AwaitStart polls a pipeline until it runs an execution, e.g. one its git trigger starts after a push.
func (cm *CloudManager) AwaitStart(ctx context.Context, client *cloudmanager.Client, pipeline cloudmanager.Pipeline, timeout time.Duration) (*cloudmanager.Execution, error) {
	interval := cm.aem.config.Values().GetDuration("cloudmanager.execution.interval")
	deadline := time.Now().Add(timeout)
	log.Infof("pipeline '%s' > awaiting an execution to start", pipeline.Name)
	var readErr error
	for {
		readCtx, cancel := cm.readContext(ctx, deadline)
		current, err := client.CurrentExecution(readCtx, pipeline)
		cancel()
		switch {
		case err == nil && current != nil:
			log.Infof("pipeline '%s' > execution '%s' started (trigger %s)", pipeline.Name, current.ID, current.Trigger)
			return current, nil
		case err == nil:
			readErr = nil
		case ctx.Err() != nil:
			return nil, fmt.Errorf("awaiting pipeline '%s' to start interrupted", pipeline.Name)
		case !cloudmanager.Transient(err):
			return nil, err
		default:
			log.Warnf("pipeline '%s' > cannot read its execution, trying again: %s", pipeline.Name, err)
			readErr = err
		}
		if !time.Now().Before(deadline) {
			return nil, &AwaitTimeoutError{What: fmt.Sprintf("pipeline '%s' start", pipeline.Name), Timeout: timeout, Cause: readErr}
		}
		if err := pause(ctx, min(interval, time.Until(deadline))); err != nil {
			return nil, fmt.Errorf("awaiting pipeline '%s' to start interrupted", pipeline.Name)
		}
	}
}

// readContext bounds a read during a wait by the wait's deadline, so retries of the read do not stretch the wait;
// a read near the deadline still gets the time of one request.
func (cm *CloudManager) readContext(ctx context.Context, deadline time.Time) (context.Context, context.CancelFunc) {
	if least := time.Now().Add(cm.aem.config.Values().GetDuration("cloudmanager.api.timeout")); least.After(deadline) {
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
func (s executionStatuses) evaluate(execution cloudmanager.Execution, until ExecutionUntil) (bool, error) {
	ended := lo.Contains(s.terminal, execution.Status)
	switch until.Mode {
	case UntilFinished:
		if ended {
			return s.ended(execution, lo.Contains(s.success, execution.Status), until)
		}
		return false, nil
	case UntilWaiting:
		if lo.SomeBy(execution.Steps(), func(step cloudmanager.StepState) bool { return lo.Contains(s.stepWaiting, step.Status) }) {
			return true, nil
		}
	case UntilStep, UntilStepFinished:
		step, err := selectStep(execution, until.Action, until.EnvironmentType)
		if err != nil {
			return false, err
		}
		if step != nil {
			if lo.Contains(s.stepFailure, step.Status) {
				return false, s.endedError(execution, step, until)
			}
			if until.Mode == UntilStep && (lo.Contains(s.stepWaiting, step.Status) || lo.Contains(s.stepSuccess, step.Status)) {
				// a step that finished has passed what was awaited, e.g. an approval given before a retried job looks
				return true, nil
			}
			if until.Mode == UntilStepFinished && lo.Contains(s.stepSuccess, step.Status) {
				return true, nil
			}
		}
	case UntilDeployCommand:
		if passed, step := deployCommandPassed(execution, until, s.stepSuccess); passed {
			return true, nil
		} else if step != nil && lo.Contains(s.stepFailure, step.Status) {
			return false, s.endedError(execution, step, until)
		}
	}
	if ended {
		return s.ended(execution, false, until)
	}
	return false, nil
}

func (s executionStatuses) ended(execution cloudmanager.Execution, met bool, until ExecutionUntil) (bool, error) {
	if met {
		return true, nil
	}
	failed, _ := lo.Find(execution.Steps(), func(step cloudmanager.StepState) bool { return lo.Contains(s.stepFailure, step.Status) })
	var step *cloudmanager.StepState
	if failed.Status != "" {
		step = &failed
	}
	return false, s.endedError(execution, step, until)
}

// endedError tells that the execution ended, or a step failed, without what was awaited; cancelled when the execution
// or the step was, whichever the read caught first.
func (s executionStatuses) endedError(execution cloudmanager.Execution, step *cloudmanager.StepState, until ExecutionUntil) *ExecutionEndedError {
	cancelled := lo.Contains(s.cancelled, execution.Status) || (step != nil && lo.Contains(s.stepCancelled, step.Status))
	return &ExecutionEndedError{Execution: execution, Cancelled: cancelled, Step: step, Awaited: until}
}

// selectStep finds the step of an action, optionally on an environment type; nil when the execution has no such step yet.
func selectStep(execution cloudmanager.Execution, action, environmentType string) (*cloudmanager.StepState, error) {
	matching := lo.Filter(execution.Steps(), func(step cloudmanager.StepState, _ int) bool {
		return step.Action == action && (environmentType == "" || step.EnvironmentType == environmentType)
	})
	switch len(matching) {
	case 0:
		return nil, nil
	case 1:
		return &matching[0], nil
	default:
		types := lo.Uniq(lo.Map(matching, func(step cloudmanager.StepState, _ int) string { return step.EnvironmentType }))
		return nil, fmt.Errorf("step '%s' is ambiguous in execution '%s'; add an environment type, one of: %s", action, execution.ID, strings.Join(types, ", "))
	}
}

// deployCommandPassed tells whether the AMS deploy command has passed: a later command is current, or its step has finished.
// It also holds when the command passed before polling began.
func deployCommandPassed(execution cloudmanager.Execution, until ExecutionUntil, stepSuccess []string) (bool, *cloudmanager.StepState) {
	for _, step := range execution.Steps() {
		command, ok := lo.Find(step.Details.DeployCommands, func(c cloudmanager.DeployCommand) bool {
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

func executionProgress(execution cloudmanager.Execution) string {
	running, ok := lo.Find(execution.Steps(), func(step cloudmanager.StepState) bool {
		return step.Status != "NOT_STARTED" && step.Status != "FINISHED"
	})
	if !ok {
		return fmt.Sprintf("status '%s'", execution.Status)
	}
	progress := fmt.Sprintf("status '%s', step '%s' is '%s'", execution.Status, running.Label(), running.Status)
	if current := running.Details.CurrentDeployCommandID; current != "" {
		if command, found := lo.Find(running.Details.DeployCommands, func(c cloudmanager.DeployCommand) bool { return c.ID == current }); found {
			progress += fmt.Sprintf(", deploy command '%s:%s'", command.Type, command.Instance)
		}
	}
	return progress
}

// AwaitEnvironment polls an environment until its status is one of 'cloudmanager.environment_status.ready'.
func (cm *CloudManager) AwaitEnvironment(ctx context.Context, programRef, ref string, timeout time.Duration) (*cloudmanager.Environment, error) {
	cv := cm.aem.config.Values()
	ready := cv.GetStringSlice("cloudmanager.environment_status.ready")
	interval := cv.GetDuration("cloudmanager.environment_status.interval")
	deadline := time.Now().Add(timeout)
	reported := ""
	name := lo.CoalesceOrEmpty(ref, cm.Environment)
	var environment *cloudmanager.Environment
	var readErr error
	for {
		readCtx, cancel := cm.readContext(ctx, deadline)
		_, read, err := cm.FindEnvironment(readCtx, programRef, ref)
		cancel()
		switch {
		case err == nil:
			environment, readErr, name = read, nil, read.Name
			if lo.Contains(ready, environment.Status) {
				log.Infof("environment '%s' > %s", name, environment.Status)
				return environment, nil
			}
			if environment.Status != reported {
				log.Infof("environment '%s' > awaiting %s, now %s", name, strings.Join(ready, " or "), environment.Status)
				reported = environment.Status
			}
		case ctx.Err() != nil:
			return environment, fmt.Errorf("awaiting environment '%s' interrupted", name)
		case !cloudmanager.Transient(err):
			return environment, err
		default:
			log.Warnf("environment '%s' > cannot read it, trying again: %s", name, err)
			readErr = err
		}
		if !time.Now().Before(deadline) {
			return environment, &AwaitTimeoutError{What: fmt.Sprintf("environment '%s' %s", name, strings.Join(ready, " or ")), Timeout: timeout, Cause: readErr}
		}
		if err := pause(ctx, min(interval, time.Until(deadline))); err != nil {
			return environment, fmt.Errorf("awaiting environment '%s' interrupted", name)
		}
	}
}
