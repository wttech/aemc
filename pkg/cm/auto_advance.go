package cm

import (
	"context"
	"errors"
	"fmt"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
)

// AutoAdvancer advances the waiting steps it selects while an execution is awaited, e.g. approvals of a pipeline whose
// releases CI decides. Only the named steps are advanced, never every waiting step, so a person's decision is not skipped by accident.
type AutoAdvancer struct {
	ctx             context.Context
	client          *Client
	statuses        Statuses
	pipeline        Pipeline
	steps           []StepSelector
	overrideMetrics bool
	advanced        map[string]bool
}

// NewAutoAdvancer advances the steps selected by steps; a quality gate only with overrideMetrics.
// It refuses what is awaited when advancing would skip it: waiting for any step, or for a step it advances.
func NewAutoAdvancer(ctx context.Context, client *Client, statuses Statuses, pipeline Pipeline, steps []StepSelector, overrideMetrics bool, until ExecutionUntil) (*AutoAdvancer, error) {
	if until.Mode == UntilWaiting {
		return nil, fmt.Errorf("'--until %s' cannot be awaited while steps are advanced automatically", until)
	}
	if until.Mode == UntilStep {
		if advanced, found := lo.Find(steps, func(s StepSelector) bool { return selectorsOverlap(s, until.Step) }); found {
			return nil, fmt.Errorf("'--until %s' cannot be awaited while step '%s' is advanced automatically", until, advanced)
		}
	}
	return &AutoAdvancer{ctx: ctx, client: client, statuses: statuses, pipeline: pipeline, steps: steps, overrideMetrics: overrideMetrics, advanced: map[string]bool{}}, nil
}

// Watch is an AwaitOptions.Watch.
// A nil AutoAdvancer advances nothing.
func (a *AutoAdvancer) Watch(execution Execution) error {
	if a == nil {
		return nil
	}
	for _, step := range execution.Steps() {
		if a.advanced[step.ID] || !lo.Contains(a.statuses.StepWaiting, step.Status) || !lo.SomeBy(a.steps, func(s StepSelector) bool { return s.Matches(step) }) {
			continue
		}
		_, err := Decide(a.ctx, a.client, a.statuses, a.pipeline, execution, DecideOptions{Decision: DecisionAdvance, StepID: step.ID, OverrideMetrics: a.overrideMetrics})
		var unknown *DecisionUnknownError
		switch {
		case err == nil:
			a.advanced[step.ID] = true
		case Transient(err) && !errors.As(err, &unknown):
			// the step still waits, as read after the failure, so the next read tries again
			log.Warnf("execution '%s' > cannot advance step '%s' automatically yet, trying again: %s", execution.ID, step.Label(), err)
		default:
			return fmt.Errorf("cannot advance step '%s' automatically: %w", step.Label(), err)
		}
	}
	return nil
}

// Advanced tells whether any step was advanced, so the command changed the execution.
func (a *AutoAdvancer) Advanced() bool {
	return a != nil && len(a.advanced) > 0
}

// selectorsOverlap tells whether two selectors may select the same step.
func selectorsOverlap(a, b StepSelector) bool {
	return a.Action == b.Action && (a.EnvironmentType == "" || b.EnvironmentType == "" || a.EnvironmentType == b.EnvironmentType)
}

// Watches combines watches into one; the first error ends the wait.
func Watches(watches ...func(Execution) error) func(Execution) error {
	watches = lo.Filter(watches, func(w func(Execution) error, _ int) bool { return w != nil })
	if len(watches) == 0 {
		return nil
	}
	return func(execution Execution) error {
		for _, watch := range watches {
			if err := watch(execution); err != nil {
				return err
			}
		}
		return nil
	}
}
