package cm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/common/fmtx"
)

// What 'pipeline run' does when the pipeline already runs an execution.
const (
	IfBusyFail = "fail"
	// IfBusyAttach follows the running execution, whoever started it.
	IfBusyAttach = "attach"
	// IfBusyAttachOwn follows the running execution only when these credentials started it, so a repeated CI job picks up
	// what its first attempt started and never someone else's run.
	IfBusyAttachOwn = "attach-own"
	// IfBusyCancel cancels the running execution and starts a new one, once it has ended. An execution these credentials
	// started that builds the requested ref is followed instead, so a repeated CI job does not cancel its first attempt.
	IfBusyCancel = "cancel"
)

func IfBusyValues() []string {
	return []string{IfBusyFail, IfBusyAttach, IfBusyAttachOwn, IfBusyCancel}
}

// RefRestorePrevious asks to point the pipeline back at the ref it had before the run changed it.
// It cannot be a git ref, as refs never contain ':'.
const RefRestorePrevious = ":previous"

// RunOptions say how to start a pipeline.
type RunOptions struct {
	// Ref is the git branch or tag to build; the build phases are pointed at it first. When attaching, only an execution building it is followed.
	Ref string
	// Commit is the git commit to build, e.g. the one 'repository publish' pushed: an execution building it is followed whatever
	// IfBusy says, and so is one its push started before the commit is known; when attaching, an execution known to build
	// another commit is not followed; the commit is also checked while awaiting (CommitGuard).
	Commit string
	IfBusy string
	// RefRestore is the ref to point the pipeline back at after the run: RefRestorePrevious, a ref, or empty to keep Ref.
	RefRestore string
	// CancelTimeout bounds waiting for a cancelled execution to end with IfBusyCancel; zero means the execution timeout.
	CancelTimeout time.Duration
}

// PipelineRun is the outcome of starting a pipeline.
type PipelineRun struct {
	Execution   *Execution
	Started     bool   // false when attached to an execution that was already running
	PreviousRef string // the ref the build phases had before Ref changed it
	RestoreRef  string // the ref to point the pipeline back at after the build; empty when there is nothing to restore
	RefRestored bool   // the ref was put back at once, as the start did not happen
}

// Runner starts pipelines with one credential.
type Runner struct {
	Client *Client
	// Identity is the IMS user the credential acts as, as Cloud Manager records it in 'execution.user'; empty when unknown.
	Identity string
	// Settings judge executions: the start skew tells how much earlier than a start whose answer was lost the running execution
	// may be created to be taken as its own; the statuses and the timeout serve cancelling a running execution.
	Settings ExecutionSettings
}

// Run starts a pipeline, or attaches to its running execution as opts.IfBusy says.
// Starting is not repeatable, so when the answer to the start is lost, the running execution is read instead:
// one these credentials started a moment ago is taken as this run's own.
func (r Runner) Run(ctx context.Context, pipeline Pipeline, opts RunOptions) (PipelineRun, error) {
	client := r.Client
	run := PipelineRun{}
	identity := r.Identity
	current, err := client.CurrentExecution(ctx, pipeline)
	if err != nil {
		return run, err
	}
	if current != nil && followsCommit(pipeline, *current, opts) {
		return PipelineRun{Execution: current, RestoreRef: restoreTarget(pipeline, opts, "")}, nil
	}
	if current != nil && opts.IfBusy == IfBusyCancel {
		if ownExecution(*current, identity) && (opts.Ref == "" || buildingRef(*current, pipeline) == opts.Ref) {
			log.Infof("pipeline %s > execution '%s' was started by these credentials, so it is followed instead of cancelled", fmtx.Quote(pipeline.Name), current.ID)
			return PipelineRun{Execution: current, RestoreRef: restoreTarget(pipeline, opts, "")}, nil
		}
		if err := r.cancelRunning(ctx, pipeline, *current, lo.Ternary(opts.CancelTimeout > 0, opts.CancelTimeout, r.Settings.Timeout)); err != nil {
			return run, err
		}
		current = nil
	}
	if current != nil {
		attached, err := whenBusy(pipeline, *current, opts, identity)
		if err == nil {
			attached.RestoreRef = restoreTarget(pipeline, opts, "")
		}
		return attached, err
	}
	if opts.Ref != "" && pipeline.Ref() == "" {
		return run, fmt.Errorf("pipeline %s builds no code from git, so '--ref' does not apply to it", fmtx.Quote(pipeline.Name))
	}
	if opts.Ref != "" && opts.Ref != pipeline.Ref() {
		// another job may start the pipeline between this update and the start below; the API offers no atomic way,
		// so the ref an execution builds is checked while awaiting it, and CI should run one deployment per pipeline at a time
		previousRef := pipeline.Ref()
		updated, err := client.SetRef(ctx, pipeline, opts.Ref)
		if err != nil {
			return run, err
		}
		run.PreviousRef = previousRef
		pipeline = *updated
		log.Infof("pipeline %s > ref changed from '%s' to '%s'", fmtx.Quote(pipeline.Name), previousRef, opts.Ref)
	}
	run.RestoreRef = restoreTarget(pipeline, opts, run.PreviousRef)
	requested := time.Now()
	execution, err := client.StartExecution(ctx, pipeline)
	if err == nil && execution.ID == "" {
		err = fmt.Errorf("the answer to the start names no execution")
	}
	switch {
	case err == nil:
		log.Infof("pipeline %s > started execution '%s'", fmtx.Quote(pipeline.Name), execution.ID)
	case errors.Is(err, ErrBusy):
		// started by someone else in the meantime
		current, readErr := client.CurrentExecution(ctx, pipeline)
		if readErr != nil || current == nil {
			return notStarted(ctx, client, pipeline, run, opts, &PipelineBusyError{Pipeline: pipeline.Name})
		}
		attached, busyErr := whenBusy(pipeline, *current, opts, identity)
		attached.PreviousRef, attached.RestoreRef = run.PreviousRef, run.RestoreRef
		if busyErr != nil {
			return notStarted(ctx, client, pipeline, attached, opts, busyErr)
		}
		return attached, nil
	case Permanent(err) || TokenFailure(err):
		// refused, or not sent at all as no access token was obtained
		return notStarted(ctx, client, pipeline, run, opts, err)
	default:
		execution = r.adoptLostStart(ctx, pipeline, requested)
		if execution == nil {
			return run, fmt.Errorf("cannot tell whether pipeline %s started: %w; check with 'aem cloudmanager execution read --current' before running it again", fmtx.Quote(pipeline.Name), err)
		}
		log.Warnf("pipeline %s > the answer to the start was lost (%s); execution '%s' started by these credentials at that moment is this run", fmtx.Quote(pipeline.Name), err, execution.ID)
	}
	run.Execution = execution
	run.Started = true
	return run, nil
}

// notStarted ends a run whose start surely did not happen; with a ref to restore, the pipeline is pointed back at it at once,
// as no build of this run will take the requested ref.
func notStarted(ctx context.Context, client *Client, pipeline Pipeline, run PipelineRun, opts RunOptions, err error) (PipelineRun, error) {
	if run.PreviousRef == "" || run.RestoreRef == "" {
		return run, err
	}
	restored, restoreErr := restoreRef(ctx, client, pipeline, opts.Ref, run.RestoreRef)
	if restoreErr != nil {
		log.Errorf("pipeline %s > cannot restore ref '%s': %s; %s", fmtx.Quote(pipeline.Name), run.RestoreRef, restoreErr, RestoreRefHint(run.RestoreRef))
	}
	run.RefRestored = restored
	return run, err
}

// restoreTarget resolves which ref to point the pipeline back at after the run; empty when there is nothing to restore.
func restoreTarget(pipeline Pipeline, opts RunOptions, previousRef string) string {
	switch opts.RefRestore {
	case "":
		return ""
	case RefRestorePrevious:
		if previousRef == "" {
			log.Warnf("pipeline %s > ref not to be restored, as this run did not change it; when an earlier attempt did, name the ref to restore with '--ref-restore=<ref>'", fmtx.Quote(pipeline.Name))
		}
		return previousRef
	default:
		if opts.RefRestore == opts.Ref {
			return ""
		}
		return opts.RefRestore
	}
}

// restoreRef points the pipeline back at 'to' only while it is still at 'from', so a change someone else made meanwhile stays.
// It goes on after an interruption, as leaving the pipeline at a temporary ref would make later runs build it.
func restoreRef(ctx context.Context, client *Client, pipeline Pipeline, from, to string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), client.CallBudget())
	defer cancel()
	current, err := Read[Pipeline](ctx, client, pipeline.Links)
	if err != nil {
		return false, err
	}
	if ref := current.Ref(); ref != from {
		log.Warnf("pipeline %s > ref not restored to '%s', as it was changed to '%s' by someone else meanwhile", fmtx.Quote(current.Name), to, ref)
		return false, nil
	}
	if _, err := client.SetRef(ctx, *current, to); err != nil {
		return false, err
	}
	log.Infof("pipeline %s > ref restored to '%s'", fmtx.Quote(current.Name), to)
	return true, nil
}

// whenBusy attaches to the running execution or refuses, as opts.IfBusy says.
func whenBusy(pipeline Pipeline, current Execution, opts RunOptions, identity string) (PipelineRun, error) {
	refuse := func(reason string) (PipelineRun, error) {
		return PipelineRun{}, &PipelineBusyError{Pipeline: pipeline.Name, Execution: &current, Reason: reason}
	}
	if followsCommit(pipeline, current, opts) {
		return PipelineRun{Execution: &current}, nil
	}
	switch opts.IfBusy {
	case IfBusyAttach, IfBusyAttachOwn:
		if opts.IfBusy == IfBusyAttachOwn && !ownExecution(current, identity) {
			if identity == "" {
				return refuse("the identity of these credentials is unknown, so it cannot be told who started it")
			}
			return refuse(fmt.Sprintf("it was started by '%s', not by these credentials", current.StartedBy()))
		}
		if built := buildingRef(current, pipeline); opts.Ref != "" && built != opts.Ref {
			return refuse(fmt.Sprintf("it builds '%s', not '%s'", built, opts.Ref))
		}
		if built := current.CommitID(); opts.Commit != "" && built != "" && !SameCommit(built, opts.Commit) {
			return refuse(fmt.Sprintf("it builds commit '%s', not '%s'", built, opts.Commit))
		}
		log.Infof("pipeline %s > attached to execution '%s' (%s, trigger %s, started by %s)", fmtx.Quote(pipeline.Name), current.ID, current.Status, current.Trigger, current.StartedBy())
		return PipelineRun{Execution: &current}, nil
	case IfBusyCancel:
		return refuse("another execution was started right after the previous one was cancelled")
	default:
		if built := current.CommitID(); opts.Commit != "" && built != "" {
			return refuse(fmt.Sprintf("it builds commit '%s', not '%s'", built, opts.Commit))
		}
		return refuse("")
	}
}

// cancelRunning cancels the running execution and waits until it ends, so the pipeline is free to start.
func (r Runner) cancelRunning(ctx context.Context, pipeline Pipeline, current Execution, timeout time.Duration) error {
	log.Warnf("pipeline %s > cancelling execution '%s' (%s, started by %s) to start a new one", fmtx.Quote(pipeline.Name), current.ID, current.Status, current.StartedBy())
	deadline := time.Now().Add(timeout)
	decided, err := CancelExecution(ctx, r.Client, r.Settings, pipeline, current, timeout)
	if err != nil {
		return fmt.Errorf("cannot cancel execution '%s' of pipeline %s: %w", current.ID, fmtx.Quote(pipeline.Name), err)
	}
	_, err = AwaitExecution(ctx, r.Client, pipeline, decided.Execution, r.Settings, AwaitOptions{Until: ExecutionUntil{Mode: UntilFinished}, Timeout: max(time.Until(deadline), 0)})
	var ended *ExecutionEndedError
	if err != nil && !errors.As(err, &ended) {
		return fmt.Errorf("cannot await the cancelled execution '%s' of pipeline %s: %w", current.ID, fmtx.Quote(pipeline.Name), err)
	}
	return nil
}

// adoptLostStart finds the execution a start whose answer was lost has begun: running, started by these credentials, not before the start.
func (r Runner) adoptLostStart(ctx context.Context, pipeline Pipeline, requested time.Time) *Execution {
	current, err := r.Client.CurrentExecution(ctx, pipeline)
	if err != nil || current == nil || !ownExecution(*current, r.Identity) {
		return nil
	}
	if created := current.CreatedTime(); created.IsZero() || created.Before(requested.Add(-r.Settings.StartSkew)) {
		return nil
	}
	return current
}

// ownExecution tells whether these credentials started the execution; never when their identity is unknown.
func ownExecution(execution Execution, identity string) bool {
	return identity != "" && strings.EqualFold(execution.User, identity)
}

// followsCommit tells whether the running execution is this run's as it builds the requested commit (and ref), whatever IfBusy says.
func followsCommit(pipeline Pipeline, current Execution, opts RunOptions) bool {
	if opts.Commit == "" || !buildsCommit(current, opts.Commit) || (opts.Ref != "" && buildingRef(current, pipeline) != opts.Ref) {
		return false
	}
	if current.CommitID() == "" {
		log.Infof("pipeline %s > execution '%s' was started by a push, so it is followed; its commit is checked once known", fmtx.Quote(pipeline.Name), current.ID)
	} else {
		log.Infof("pipeline %s > execution '%s' builds commit '%s', so it is followed (trigger %s, started by %s)", fmtx.Quote(pipeline.Name), current.ID, opts.Commit, current.Trigger, current.StartedBy())
	}
	return true
}

// buildsCommit tells whether the execution builds the commit: as its build step tells, or, while that is not known yet,
// when a push started it, as publishing the commit does; CommitGuard checks the latter once the commit is known.
// Cloud Manager remembers a push and builds it on commit once the pipeline is free, also after a manual start
// (Adobe behavior cm-pending-push), so such an execution may build an earlier commit and is refused then.
func buildsCommit(execution Execution, commit string) bool {
	if built := execution.CommitID(); built != "" {
		return SameCommit(built, commit)
	}
	return execution.Trigger == TriggerOnCommit
}

// buildingRef is the ref an execution builds: as its build step tells, else as the pipeline is set up now.
func buildingRef(execution Execution, pipeline Pipeline) string {
	return lo.CoalesceOrEmpty(execution.Branch(), pipeline.Ref())
}
