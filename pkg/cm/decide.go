package cm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
)

// Decisions on a step of a running execution.
const (
	// DecisionAdvance lets a waiting step go on: approves, starts a managed deployment, resumes a paused deployment
	// or overrides the failed metrics of a quality gate.
	DecisionAdvance = "advance"
	// DecisionCancel stops the execution at a step: rejects an approval, stops a paused deployment or cancels a running step.
	DecisionCancel = "cancel"
)

// Step actions whose decision has a body of its own; any other waiting step is a quality gate, decided by its metrics.
const (
	ActionApproval = "approval"
	ActionManaged  = "managed"
	ActionDeploy   = "deploy"
	ActionSchedule = "schedule"
)

// Link relations of a step.
const (
	relAdvance = "pipeline/advance"
	relCancel  = "pipeline/cancel"
	relLogs    = "pipeline/logs"
	relMetrics = "pipeline/metrics"
)

// StepSelector selects a step by its action and, when the action repeats, by its environment type, e.g. 'deploy:prod'.
type StepSelector struct {
	Action          string
	EnvironmentType string
}

// ParseStepSelector reads '<action>[:<environmentType>]'.
func ParseStepSelector(value string) (StepSelector, error) {
	action, environmentType, _ := strings.Cut(value, ":")
	if action == "" {
		return StepSelector{}, fmt.Errorf("step '%s' must be '<action>[:<environmentType>]', e.g. 'approval' or 'deploy:prod'", value)
	}
	return StepSelector{Action: action, EnvironmentType: environmentType}, nil
}

func (s StepSelector) String() string {
	return strings.TrimSuffix(s.Action+":"+s.EnvironmentType, ":")
}

// Matches tells whether the selector selects the step.
func (s StepSelector) Matches(step StepState) bool {
	return step.Action == s.Action && (s.EnvironmentType == "" || step.EnvironmentType == s.EnvironmentType)
}

// DecideOptions say what to tell which step.
type DecideOptions struct {
	Decision string
	// Step asserts which step is decided; without it, the waiting step is advanced or the current step is cancelled.
	// A repeated call can tell that its decision was already made only when it names the step.
	Step *StepSelector
	// StepID decides the step of this ID, as read before; it takes precedence over Step.
	StepID string
	// OverrideMetrics allows advancing a quality gate by overriding its failed important metrics.
	OverrideMetrics bool
	// ScheduleAt sets when a waiting schedule step deploys; zero deploys immediately.
	ScheduleAt time.Time
	// Body replaces the body aemc derives from the step's action, for an Adobe change before an aemc release.
	Body map[string]any
}

// StepDecided is the outcome of a decision.
type StepDecided struct {
	Execution Execution
	Step      *StepState
	// Changed is false when the step was already decided, e.g. by an earlier attempt of the same CI job.
	Changed bool
}

// Decide tells a step of a running execution to go on or to stop. It is safe to repeat: a step already decided is reported
// unchanged, and when the answer to the decision is lost, the execution is read again to tell whether it arrived.
func Decide(ctx context.Context, client *Client, statuses Statuses, pipeline Pipeline, execution Execution, opts DecideOptions) (StepDecided, error) {
	result := StepDecided{Execution: execution}
	step, err := statuses.decisionStep(execution, opts)
	if err != nil {
		return result, err
	}
	result.Step = step
	if settled, err := statuses.settled(execution, step, opts.Decision); err != nil || settled {
		return result, err
	}
	rel, body, err := decisionRequest(ctx, client, statuses, *step, opts)
	if err != nil {
		return result, err
	}
	sendErr := client.putStep(ctx, *step, rel, body)
	if sendErr == nil {
		log.Infof("execution '%s' > step '%s' %s", execution.ID, step.Label(), Decided(opts.Decision))
		result.Changed = true
		if refreshed, again := readAgain(ctx, client, pipeline, execution, step.ID); again != nil {
			result.Execution, result.Step = *refreshed, again
		}
		return result, nil
	}
	if TokenFailure(sendErr) {
		return result, sendErr
	}
	// the answer may be lost, or the step was decided by someone else meanwhile: the execution tells
	refreshed, again := readAgain(ctx, client, pipeline, execution, step.ID)
	if refreshed == nil {
		return result, &DecisionUnknownError{Step: step.Label(), Decision: opts.Decision, ExecutionID: execution.ID, Cause: sendErr}
	}
	result.Execution = *refreshed
	if again == nil {
		return result, sendErr
	}
	result.Step = again
	settled, err := statuses.settledAfterSending(*refreshed, again, opts.Decision)
	if err != nil {
		return result, err
	}
	if !settled {
		return result, sendErr
	}
	result.Changed = !Permanent(sendErr) // a refused request was not ours, a lost answer was
	log.Warnf("execution '%s' > step '%s' is '%s' after the request failed (%s)", execution.ID, again.Label(), again.Status, sendErr)
	return result, nil
}

// readAgain reads the execution and its step once more, also after an interruption; nils when it cannot be read.
func readAgain(ctx context.Context, client *Client, pipeline Pipeline, execution Execution, stepID string) (*Execution, *StepState) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), client.CallBudget())
	defer cancel()
	refreshed, err := client.Execution(ctx, pipeline, execution.ID)
	if err != nil {
		return nil, nil
	}
	step, found := lo.Find(refreshed.Steps(), func(s StepState) bool { return s.ID == stepID })
	if !found {
		return refreshed, nil
	}
	return refreshed, &step
}

// CancelExecution cancels the current step of an execution. When no step runs yet, e.g. right after the start or between
// two steps, it reads the execution again until one does or the timeout passes.
func CancelExecution(ctx context.Context, client *Client, settings ExecutionSettings, pipeline Pipeline, execution Execution, timeout time.Duration) (StepDecided, error) {
	deadline := time.Now().Add(timeout)
	for {
		decided, err := Decide(ctx, client, settings.Status, pipeline, execution, DecideOptions{Decision: DecisionCancel})
		var notRunning *StepNotRunningError
		if !errors.As(err, &notRunning) || !time.Now().Before(deadline) {
			return decided, err
		}
		log.Infof("execution '%s' > no step runs to cancel yet, trying again", execution.ID)
		if err := pause(ctx, min(settings.Interval, time.Until(deadline))); err != nil {
			return decided, &AwaitInterruptedError{ExecutionID: execution.ID}
		}
		readCtx, cancel := readContext(ctx, deadline, client.RequestTimeout())
		refreshed, readErr := client.Execution(readCtx, pipeline, execution.ID)
		cancel()
		switch {
		case readErr == nil:
			execution = *refreshed
		case ctx.Err() != nil:
			return decided, &AwaitInterruptedError{ExecutionID: execution.ID}
		case !Transient(readErr):
			return decided, readErr
		}
	}
}

// decisionStep finds the step to decide: the selected one, else the waiting one (advance) or the current one (cancel).
func (s Statuses) decisionStep(execution Execution, opts DecideOptions) (*StepState, error) {
	if opts.StepID != "" {
		step, found := lo.Find(execution.Steps(), func(step StepState) bool { return step.ID == opts.StepID })
		if !found {
			return nil, fmt.Errorf("execution '%s' has no step of ID '%s'", execution.ID, opts.StepID)
		}
		return &step, nil
	}
	if opts.Step != nil {
		return FindStep(execution, *opts.Step)
	}
	if opts.Decision == DecisionCancel {
		if s.over(execution) {
			return nil, nil
		}
		step, ok := lo.Find(execution.Steps(), func(step StepState) bool {
			return !lo.Contains(s.StepSuccess, step.Status) && !lo.Contains(s.StepFailure, step.Status)
		})
		if !ok {
			return nil, &StepNotRunningError{ExecutionID: execution.ID}
		}
		return &step, nil
	}
	waiting := lo.Filter(execution.Steps(), func(step StepState, _ int) bool { return lo.Contains(s.StepWaiting, step.Status) })
	switch len(waiting) {
	case 1:
		return &waiting[0], nil
	case 0:
		return nil, fmt.Errorf("execution '%s' (%s) has no waiting step; name the step with '--step', so a repeated call tells that it was already advanced", execution.ID, execution.Status)
	default:
		return nil, fmt.Errorf("execution '%s' has more than one waiting step; name one with '--step': %s", execution.ID, stepLabels(waiting))
	}
}

// settled tells whether the decision has nothing left to do, or fails when it can no longer be made.
func (s Statuses) settled(execution Execution, step *StepState, decision string) (bool, error) {
	if step == nil { // cancelling an execution that is over
		log.Infof("execution '%s' > nothing to cancel, it is '%s'", execution.ID, execution.Status)
		return true, nil
	}
	status := step.Status
	waiting := lo.Contains(s.StepWaiting, status)
	stopped := lo.Contains(s.StepFailure, status) || lo.Contains(s.StepCancelled, status)
	notStarted := NotStarted(status)
	switch {
	case decision == DecisionCancel && (s.over(execution) || stopped):
		log.Infof("execution '%s' > nothing to cancel, it is '%s' and step '%s' is '%s'", execution.ID, execution.Status, step.Label(), status)
		return true, nil
	case waiting && !s.over(execution):
		return false, nil
	case decision == DecisionAdvance && (stopped || s.over(execution) && !lo.Contains(s.StepSuccess, status)):
		return false, s.endedError(execution, step, ExecutionUntil{})
	case decision == DecisionCancel && notStarted:
		return false, &StepNotRunningError{ExecutionID: execution.ID, Step: step.Label()}
	case decision == DecisionAdvance && (notStarted || !lo.Contains(s.StepSuccess, status) && !waitsFirst(step.Action)):
		// a quality gate or a deployment runs before it waits, so running tells nothing about a decision
		return false, fmt.Errorf("step '%s' of execution '%s' does not wait yet (status '%s'); await it with '--until step=%s' first", step.Label(), execution.ID, status, step.Label())
	case decision == DecisionAdvance:
		log.Infof("execution '%s' > step '%s' was already advanced, it is '%s'", execution.ID, step.Label(), status)
		return true, nil
	case lo.Contains(s.StepSuccess, status):
		return false, fmt.Errorf("step '%s' of execution '%s' has already finished; cancel the execution without '--step'", step.Label(), execution.ID)
	default: // a running step is cancelled
		return false, nil
	}
}

// settledAfterSending judges a step that was waiting when the decision was sent: one that no longer waits was advanced,
// whatever its action, by this request or by someone else.
func (s Statuses) settledAfterSending(execution Execution, step *StepState, decision string) (bool, error) {
	status := step.Status
	left := !lo.Contains(s.StepWaiting, status) && !NotStarted(status)
	stopped := lo.Contains(s.StepFailure, status) || lo.Contains(s.StepCancelled, status) || s.over(execution) && !lo.Contains(s.StepSuccess, status)
	if decision == DecisionAdvance && left && !stopped {
		log.Infof("execution '%s' > step '%s' was advanced, it is '%s'", execution.ID, step.Label(), status)
		return true, nil
	}
	return s.settled(execution, step, decision)
}

// waitsFirst tells whether a step of the action waits before it does anything, so once it runs, it was advanced.
func waitsFirst(action string) bool {
	return action == ActionApproval || action == ActionManaged || action == ActionSchedule
}

// over tells whether the execution has ended or is being cancelled.
func (s Statuses) over(execution Execution) bool {
	return lo.Contains(s.Terminal, execution.Status) || lo.Contains(s.Cancelled, execution.Status)
}

// decisionRequest is the link and body of a decision, which depend on the step's action, as Adobe's API guide "Advancing and
// Cancelling Steps" defines them; the managed step of AMS, which the guide omits, as Adobe's own SDK sends it.
func decisionRequest(ctx context.Context, client *Client, statuses Statuses, step StepState, opts DecideOptions) (string, map[string]any, error) {
	waiting := lo.Contains(statuses.StepWaiting, step.Status)
	pausedDeploy := waiting && step.Action == ActionDeploy
	if opts.Body != nil {
		return lo.Ternary(opts.Decision == DecisionAdvance || pausedDeploy, relAdvance, relCancel), opts.Body, nil
	}
	if !opts.ScheduleAt.IsZero() && (opts.Decision != DecisionAdvance || step.Action != ActionSchedule) {
		return "", nil, fmt.Errorf("a time to deploy at applies to advancing a schedule step, not to step '%s'", step.Label())
	}
	if opts.Decision == DecisionCancel {
		switch {
		case step.Action == ActionApproval:
			return relCancel, map[string]any{"approved": false}, nil
		case step.Action == ActionManaged:
			return relCancel, map[string]any{"start": false}, nil
		case pausedDeploy:
			return relAdvance, map[string]any{"resume": false}, nil
		case waiting && step.Action != ActionSchedule:
			return relCancel, map[string]any{"override": false}, nil
		default:
			return relCancel, map[string]any{"cancel": true}, nil
		}
	}
	switch step.Action {
	case ActionApproval:
		return relAdvance, map[string]any{"approved": true}, nil
	case ActionManaged:
		return relAdvance, map[string]any{"start": true}, nil
	case ActionDeploy:
		return relAdvance, map[string]any{"resume": true}, nil
	case ActionSchedule:
		return scheduleRequest(step, opts.ScheduleAt)
	}
	metrics, err := client.StepMetrics(ctx, step)
	if err != nil {
		return "", nil, err
	}
	blocking := lo.Filter(metrics.Metrics, func(m Metric, _ int) bool { return m.Blocking() })
	if !opts.OverrideMetrics {
		if len(blocking) == 0 {
			return "", nil, fmt.Errorf("step '%s' waits, though no important metric failed; add '--override-metrics' to let it go on", step.Label())
		}
		return "", nil, fmt.Errorf("step '%s' waits for its failed important metrics to be overridden: %s; add '--override-metrics' to override them", step.Label(), metricLabels(blocking))
	}
	return relAdvance, map[string]any{"metrics": lo.Map(blocking, func(m Metric, _ int) map[string]any { return m.overridden() })}, nil
}

// scheduleRequest sets when a waiting schedule step deploys: immediately when at is zero, else at that time.
func scheduleRequest(step StepState, at time.Time) (string, map[string]any, error) {
	if at.IsZero() {
		return relAdvance, map[string]any{"type": "IMMEDIATE"}, nil
	}
	if !at.After(time.Now()) {
		return "", nil, fmt.Errorf("step '%s' cannot be scheduled at %s, which has passed", step.Label(), at.Format(time.RFC3339))
	}
	return relAdvance, map[string]any{"type": "SCHEDULED", "schedule": at.UTC().Format("2006-01-02T15:04:05.000Z")}, nil
}

// Decided is the past tense of a decision, for messages.
func Decided(decision string) string {
	return lo.Ternary(decision == DecisionAdvance, "advanced", "cancelled")
}

func stepLabels(steps []StepState) string {
	return strings.Join(lo.Map(steps, func(step StepState, _ int) string { return fmt.Sprintf("%s (%s)", step.Label(), step.Status) }), ", ")
}

func metricLabels(metrics []Metric) string {
	return strings.Join(lo.Map(metrics, func(m Metric, _ int) string {
		return fmt.Sprintf("%s (%s %s %s)", m.KPI, m.ActualValue, lo.CoalesceOrEmpty(m.Comparator, "vs"), m.ExpectedValue)
	}), ", ")
}
