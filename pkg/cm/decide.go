package cm

import (
	"context"
	"fmt"
	"strings"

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

// The step links a decision goes through.
const (
	relAdvance = "pipeline/advance"
	relCancel  = "pipeline/cancel"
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
	// OverrideMetrics allows advancing a quality gate by overriding its failed important metrics.
	OverrideMetrics bool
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
		log.Infof("execution '%s' > step '%s' %s", execution.ID, step.Label(), decided(opts.Decision))
		result.Changed = true
		return result, nil
	}
	if TokenFailure(sendErr) {
		return result, sendErr
	}
	// the answer may be lost, or the step was decided by someone else meanwhile: the execution tells
	readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), client.CallBudget())
	defer cancel()
	refreshed, readErr := client.Execution(readCtx, pipeline, execution.ID)
	if readErr != nil {
		return result, fmt.Errorf("cannot tell whether step '%s' was %s: %w; check with 'aem cloudmanager execution read --execution %s'", step.Label(), decided(opts.Decision), sendErr, execution.ID)
	}
	result.Execution = *refreshed
	again, found := lo.Find(refreshed.Steps(), func(s StepState) bool { return s.ID == step.ID })
	if !found {
		return result, sendErr
	}
	result.Step = &again
	settled, err := statuses.settled(*refreshed, &again, opts.Decision)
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

// decisionStep finds the step to decide: the selected one, else the waiting one (advance) or the current one (cancel).
func (s Statuses) decisionStep(execution Execution, opts DecideOptions) (*StepState, error) {
	if opts.Step != nil {
		step, err := selectStep(execution, *opts.Step)
		if err != nil {
			return nil, err
		}
		if step == nil {
			return nil, fmt.Errorf("execution '%s' has no step '%s'; its steps: %s", execution.ID, opts.Step, stepLabels(execution.Steps()))
		}
		return step, nil
	}
	if opts.Decision == DecisionCancel {
		if s.over(execution) {
			return nil, nil
		}
		step, ok := lo.Find(execution.Steps(), func(step StepState) bool {
			return !lo.Contains(s.StepSuccess, step.Status) && !lo.Contains(s.StepFailure, step.Status)
		})
		if !ok {
			return nil, fmt.Errorf("execution '%s' (%s) runs no step to cancel at this moment; try again", execution.ID, execution.Status)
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
	notStarted := status == "" || status == "NOT_STARTED"
	switch {
	case decision == DecisionCancel && (s.over(execution) || stopped):
		log.Infof("execution '%s' > nothing to cancel, it is '%s' and step '%s' is '%s'", execution.ID, execution.Status, step.Label(), status)
		return true, nil
	case waiting && !s.over(execution):
		return false, nil
	case decision == DecisionAdvance && (stopped || s.over(execution) && !lo.Contains(s.StepSuccess, status)):
		return false, s.endedError(execution, step, ExecutionUntil{})
	case notStarted:
		return false, fmt.Errorf("step '%s' of execution '%s' does not %s yet; await it with '--until step=%s' first", step.Label(), execution.ID, lo.Ternary(decision == DecisionAdvance, "wait", "run"), step.Label())
	case decision == DecisionAdvance:
		log.Infof("execution '%s' > step '%s' was already advanced, it is '%s'", execution.ID, step.Label(), status)
		return true, nil
	case lo.Contains(s.StepSuccess, status):
		return false, fmt.Errorf("step '%s' of execution '%s' has already finished; cancel the execution without '--step'", step.Label(), execution.ID)
	default: // a running step is cancelled
		return false, nil
	}
}

// over tells whether the execution has ended or is being cancelled.
func (s Statuses) over(execution Execution) bool {
	return lo.Contains(s.Terminal, execution.Status) || lo.Contains(s.Cancelled, execution.Status)
}

// decisionRequest is the link and body of a decision, which depend on the step's action, as in Adobe's own SDK.
func decisionRequest(ctx context.Context, client *Client, statuses Statuses, step StepState, opts DecideOptions) (string, map[string]any, error) {
	waiting := lo.Contains(statuses.StepWaiting, step.Status)
	pausedDeploy := waiting && step.Action == ActionDeploy
	if opts.Body != nil {
		return lo.Ternary(opts.Decision == DecisionAdvance || pausedDeploy, relAdvance, relCancel), opts.Body, nil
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
		return "", nil, fmt.Errorf("step '%s' waits for a schedule, which is set in Cloud Manager", step.Label())
	}
	metrics, err := client.StepMetrics(ctx, step)
	if err != nil {
		return "", nil, err
	}
	blocking := lo.Filter(metrics.Metrics, func(m Metric, _ int) bool { return m.Blocking() })
	if !opts.OverrideMetrics {
		return "", nil, fmt.Errorf("step '%s' waits for its failed important metrics to be overridden: %s; add '--override-metrics' to override them", step.Label(), metricLabels(blocking))
	}
	return relAdvance, map[string]any{"metrics": lo.Map(blocking, func(m Metric, _ int) map[string]any { return m.overridden() })}, nil
}

func decided(decision string) string {
	return lo.Ternary(decision == DecisionAdvance, "advanced", "cancelled")
}

func stepLabels(steps []StepState) string {
	return strings.Join(lo.Map(steps, func(step StepState, _ int) string { return fmt.Sprintf("%s (%s)", step.Label(), step.Status) }), ", ")
}

func metricLabels(metrics []Metric) string {
	if len(metrics) == 0 {
		return "none"
	}
	return strings.Join(lo.Map(metrics, func(m Metric, _ int) string {
		return fmt.Sprintf("%s (%s %s %s)", m.KPI, m.ActualValue, lo.CoalesceOrEmpty(m.Comparator, "vs"), m.ExpectedValue)
	}), ", ")
}
