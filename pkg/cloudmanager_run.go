package pkg

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/cloudmanager"
)

// What 'pipeline run' does when the pipeline already runs an execution.
const (
	IfBusyFail = "fail"
	// IfBusyAttach follows the running execution, whoever started it.
	IfBusyAttach = "attach"
	// IfBusyAttachOwn follows the running execution only when these credentials started it, so a repeated CI job picks up
	// what its first attempt started and never someone else's run.
	IfBusyAttachOwn = "attach-own"
)

func IfBusyValues() []string { return []string{IfBusyFail, IfBusyAttach, IfBusyAttachOwn} }

// RefRestorePrevious asks to point the pipeline back at the ref it had before the run changed it.
// It cannot be a git ref, as refs never contain ':'.
const RefRestorePrevious = ":previous"

// RunOptions say how to start a pipeline.
type RunOptions struct {
	// Ref is the git branch or tag to build; the build phases are pointed at it first. When attaching, only an execution building it is followed.
	Ref    string
	IfBusy string
	// RefRestore is the ref to point the pipeline back at after the run: RefRestorePrevious, a ref, or empty to keep Ref.
	RefRestore string
}

// PipelineRun is the outcome of starting a pipeline.
type PipelineRun struct {
	Execution   *cloudmanager.Execution
	Started     bool   // false when attached to an execution that was already running
	PreviousRef string // the ref the build phases had before Ref changed it
	RestoreRef  string // the ref to point the pipeline back at after the build; empty when there is nothing to restore
	RefRestored bool   // the ref was put back at once, as the start did not happen
}

// RefMismatchError tells that an execution builds another ref than requested, e.g. when someone changed the pipeline at the same moment.
type RefMismatchError struct {
	ExecutionID string
	Requested   string
	Built       string
}

func (e *RefMismatchError) Error() string {
	return fmt.Sprintf("execution '%s' builds '%s' instead of the requested '%s'; the pipeline was changed at the same time, check it in Cloud Manager", e.ExecutionID, e.Built, e.Requested)
}

func (e *RefMismatchError) ExitStatus() string { return ExitStatusFailed }

// RunPipeline starts a pipeline, or attaches to its running execution as opts.IfBusy says.
// Starting is not repeatable, so when the answer to the start is lost, the running execution is read instead:
// one these credentials started a moment ago is taken as this run's own.
func (cm *CloudManager) RunPipeline(ctx context.Context, client *cloudmanager.Client, pipeline cloudmanager.Pipeline, opts RunOptions) (PipelineRun, error) {
	run := PipelineRun{}
	identity := cm.Identity()
	current, err := client.CurrentExecution(ctx, pipeline)
	if err != nil {
		return run, err
	}
	if current != nil {
		attached, err := cm.whenBusy(pipeline, *current, opts, identity)
		if err == nil {
			attached.RestoreRef = restoreTarget(pipeline, opts, "")
		}
		return attached, err
	}
	if opts.Ref != "" && pipeline.Ref() == "" {
		return run, fmt.Errorf("pipeline '%s' builds no code from git, so '--ref' does not apply to it", pipeline.Name)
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
		log.Infof("pipeline '%s' > ref changed from '%s' to '%s'", pipeline.Name, previousRef, opts.Ref)
	}
	run.RestoreRef = restoreTarget(pipeline, opts, run.PreviousRef)
	requested := time.Now()
	execution, err := client.StartExecution(ctx, pipeline)
	if err == nil && execution.ID == "" {
		err = fmt.Errorf("the answer to the start names no execution")
	}
	switch {
	case err == nil:
		log.Infof("pipeline '%s' > started execution '%s'", pipeline.Name, execution.ID)
	case errors.Is(err, cloudmanager.ErrBusy):
		// started by someone else in the meantime
		current, readErr := client.CurrentExecution(ctx, pipeline)
		if readErr != nil || current == nil {
			return cm.notStarted(ctx, client, pipeline, run, opts, &PipelineBusyError{Pipeline: pipeline.Name})
		}
		attached, busyErr := cm.whenBusy(pipeline, *current, opts, identity)
		attached.PreviousRef, attached.RestoreRef = run.PreviousRef, run.RestoreRef
		if busyErr != nil {
			return cm.notStarted(ctx, client, pipeline, attached, opts, busyErr)
		}
		return attached, nil
	case cloudmanager.Permanent(err) || cloudmanager.TokenFailure(err):
		// refused, or not sent at all as no access token was obtained
		return cm.notStarted(ctx, client, pipeline, run, opts, err)
	default:
		execution = cm.adoptLostStart(ctx, client, pipeline, requested, identity)
		if execution == nil {
			return run, fmt.Errorf("cannot tell whether pipeline '%s' started: %w; check with 'aem cloudmanager execution read --current' before running it again", pipeline.Name, err)
		}
		log.Warnf("pipeline '%s' > the answer to the start was lost (%s); execution '%s' started by these credentials at that moment is this run", pipeline.Name, err, execution.ID)
	}
	run.Execution = execution
	run.Started = true
	return run, nil
}

// notStarted ends a run whose start surely did not happen; with a ref to restore, the pipeline is pointed back at it at once,
// as no build of this run will take the requested ref.
func (cm *CloudManager) notStarted(ctx context.Context, client *cloudmanager.Client, pipeline cloudmanager.Pipeline, run PipelineRun, opts RunOptions, err error) (PipelineRun, error) {
	if run.PreviousRef == "" || run.RestoreRef == "" {
		return run, err
	}
	restored, restoreErr := cm.restoreRef(ctx, client, pipeline, opts.Ref, run.RestoreRef)
	if restoreErr != nil {
		log.Errorf("pipeline '%s' > cannot restore ref '%s': %s; restore it with 'aem cloudmanager pipeline run --ref %s' or in Cloud Manager", pipeline.Name, run.RestoreRef, restoreErr, run.RestoreRef)
	}
	run.RefRestored = restored
	return run, err
}

// restoreTarget resolves which ref to point the pipeline back at after the run; empty when there is nothing to restore.
func restoreTarget(pipeline cloudmanager.Pipeline, opts RunOptions, previousRef string) string {
	switch opts.RefRestore {
	case "":
		return ""
	case RefRestorePrevious:
		if previousRef == "" {
			log.Warnf("pipeline '%s' > ref not to be restored, as this run did not change it; when an earlier attempt did, name the ref to restore with '--ref-restore=<ref>'", pipeline.Name)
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
func (cm *CloudManager) restoreRef(ctx context.Context, client *cloudmanager.Client, pipeline cloudmanager.Pipeline, from, to string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cm.callBudget())
	defer cancel()
	current, err := cloudmanager.Read[cloudmanager.Pipeline](ctx, client, pipeline.Links)
	if err != nil {
		return false, err
	}
	if ref := current.Ref(); ref != from {
		log.Warnf("pipeline '%s' > ref not restored to '%s', as it was changed to '%s' by someone else meanwhile", current.Name, to, ref)
		return false, nil
	}
	if _, err := client.SetRef(ctx, *current, to); err != nil {
		return false, err
	}
	log.Infof("pipeline '%s' > ref restored to '%s'", current.Name, to)
	return true, nil
}

// callBudget is how long one API call may take with its retries.
func (cm *CloudManager) callBudget() time.Duration {
	cv := cm.aem.config.Values()
	return cv.GetDuration("cloudmanager.api.timeout")*time.Duration(cv.GetInt("cloudmanager.api.retries")+1) + cv.GetDuration("cloudmanager.api.retry_max_wait")*time.Duration(cv.GetInt("cloudmanager.api.retries"))
}

// whenBusy attaches to the running execution or refuses, as opts.IfBusy says.
func (cm *CloudManager) whenBusy(pipeline cloudmanager.Pipeline, current cloudmanager.Execution, opts RunOptions, identity string) (PipelineRun, error) {
	refuse := func(reason string) (PipelineRun, error) {
		return PipelineRun{}, &PipelineBusyError{Pipeline: pipeline.Name, Execution: &current, Reason: reason}
	}
	switch opts.IfBusy {
	case IfBusyAttach, IfBusyAttachOwn:
		if opts.IfBusy == IfBusyAttachOwn && !ownExecution(current, identity) {
			if identity == "" {
				return refuse("the identity of these credentials is unknown, so it cannot be told who started it")
			}
			return refuse(fmt.Sprintf("it was started by '%s', not by these credentials", lo.CoalesceOrEmpty(current.User, current.Trigger)))
		}
		if built := buildingRef(current, pipeline); opts.Ref != "" && built != opts.Ref {
			return refuse(fmt.Sprintf("it builds '%s', not '%s'", built, opts.Ref))
		}
		log.Infof("pipeline '%s' > attached to execution '%s' (%s, trigger %s, started by %s)", pipeline.Name, current.ID, current.Status, current.Trigger, lo.CoalesceOrEmpty(current.User, "unknown"))
		return PipelineRun{Execution: &current}, nil
	default:
		return refuse("")
	}
}

// adoptLostStart finds the execution a start whose answer was lost has begun: running, started by these credentials, not before the start.
func (cm *CloudManager) adoptLostStart(ctx context.Context, client *cloudmanager.Client, pipeline cloudmanager.Pipeline, requested time.Time, identity string) *cloudmanager.Execution {
	current, err := client.CurrentExecution(ctx, pipeline)
	if err != nil || current == nil || !ownExecution(*current, identity) {
		return nil
	}
	skew := cm.aem.config.Values().GetDuration("cloudmanager.execution.start_skew")
	if created := current.CreatedTime(); created.IsZero() || created.Before(requested.Add(-skew)) {
		return nil
	}
	return current
}

// ownExecution tells whether these credentials started the execution; never when their identity is unknown.
func ownExecution(execution cloudmanager.Execution, identity string) bool {
	return identity != "" && strings.EqualFold(execution.User, identity)
}

// buildingRef is the ref an execution builds: as its build step tells, else as the pipeline is set up now.
func buildingRef(execution cloudmanager.Execution, pipeline cloudmanager.Pipeline) string {
	return lo.CoalesceOrEmpty(execution.Branch(), pipeline.Ref())
}

// RefGuard checks that an awaited execution builds the requested ref and, when asked, points the pipeline back at another ref
// once the build step has taken the code, not earlier, as the build reads the pipeline's ref when it starts.
type RefGuard struct {
	cm        *CloudManager
	ctx       context.Context
	client    *cloudmanager.Client
	pipeline  cloudmanager.Pipeline
	ref       string
	restoreTo string
	checked   bool
	settled   bool // restored, or left on purpose
	restored  bool
	failure   error
}

// NewRefGuard guards ref; with restoreTo non-empty, the pipeline is pointed back at it after the build.
func (cm *CloudManager) NewRefGuard(ctx context.Context, client *cloudmanager.Client, pipeline cloudmanager.Pipeline, ref, restoreTo string) *RefGuard {
	return &RefGuard{cm: cm, ctx: ctx, client: client, pipeline: pipeline, ref: ref, restoreTo: restoreTo, settled: restoreTo == ""}
}

// Watch is an AwaitOptions.Watch.
func (g *RefGuard) Watch(execution cloudmanager.Execution) error {
	if !g.checked {
		if built := execution.Branch(); built != "" {
			g.checked = true
			if built != g.ref {
				if !g.settled {
					// someone else changed the pipeline at the same moment; restoring would undo their change
					log.Warnf("pipeline '%s' > ref not restored to '%s', as it was changed to '%s' by someone else meanwhile", g.pipeline.Name, g.restoreTo, built)
					g.settled = true
				}
				return &RefMismatchError{ExecutionID: execution.ID, Requested: g.ref, Built: built}
			}
		}
	}
	if g.built(execution) {
		g.restore()
	}
	return nil
}

// Finish restores the ref when the build has taken the code, reading the execution once more, as the build may have
// finished since the last read; otherwise it says how to restore the ref later. It works also after an interruption.
func (g *RefGuard) Finish(execution *cloudmanager.Execution) {
	if g.settled {
		return
	}
	if execution == nil || !g.built(*execution) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(g.ctx), g.cm.callBudget())
		defer cancel()
		if execution != nil {
			if refreshed, err := g.client.Execution(ctx, g.pipeline, execution.ID); err == nil {
				execution = refreshed
			}
		}
	}
	if execution != nil && g.built(*execution) {
		g.restore()
	}
	if g.settled {
		return
	}
	if g.failure != nil {
		log.Errorf("pipeline '%s' > cannot restore ref '%s': %s; restore it with 'aem cloudmanager pipeline run --ref %s' or in Cloud Manager", g.pipeline.Name, g.restoreTo, g.failure, g.restoreTo)
		return
	}
	log.Warnf("pipeline '%s' > ref not restored to '%s', as the build has not taken the code yet; restore it later with 'aem cloudmanager pipeline run --ref %s' or in Cloud Manager", g.pipeline.Name, g.restoreTo, g.restoreTo)
}

// Restored tells whether the ref was put back.
func (g *RefGuard) Restored() bool { return g.restored }

func (g *RefGuard) built(execution cloudmanager.Execution) bool {
	statuses := g.cm.statuses()
	if lo.Contains(statuses.terminal, execution.Status) {
		return true
	}
	build, ok := lo.Find(execution.Steps(), func(step cloudmanager.StepState) bool { return step.Action == cloudmanager.ActionBuild })
	return ok && (lo.Contains(statuses.stepSuccess, build.Status) || lo.Contains(statuses.stepFailure, build.Status))
}

// restore tries to put the ref back; a failure is kept and tried again on the next read and in Finish.
func (g *RefGuard) restore() {
	if g.settled {
		return
	}
	restored, err := g.cm.restoreRef(g.ctx, g.client, g.pipeline, g.ref, g.restoreTo)
	if err != nil {
		if g.failure == nil {
			log.Warnf("pipeline '%s' > cannot restore ref '%s' yet, trying again: %s", g.pipeline.Name, g.restoreTo, err)
		}
		g.failure = err
		return
	}
	g.settled, g.restored, g.failure = true, restored, nil
}
