package cm

import (
	"context"
	"fmt"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/common/fmtx"
)

// RefGuard checks that an awaited execution builds the requested ref and, when asked, points the pipeline back at another ref
// once the execution is over: Cloud Manager refuses changes to a pipeline while it runs (400 "Cannot update pipeline";
// Adobe behavior cm-pipeline-locked).
type RefGuard struct {
	statuses  Statuses
	ctx       context.Context
	client    *Client
	pipeline  Pipeline
	ref       string
	restoreTo string
	checked   bool
	settled   bool // restored, or left on purpose
	restored  bool
	failure   error
	err       error // the ref could not be restored after the execution ended
}

// NewRefGuard guards ref; with restoreTo non-empty, the pipeline is pointed back at it once the execution is over.
func NewRefGuard(ctx context.Context, client *Client, statuses Statuses, pipeline Pipeline, ref, restoreTo string) *RefGuard {
	return &RefGuard{statuses: statuses, ctx: ctx, client: client, pipeline: pipeline, ref: ref, restoreTo: restoreTo, settled: restoreTo == ""}
}

// Watch is an AwaitOptions.Watch.
func (g *RefGuard) Watch(execution Execution) error {
	if !g.checked {
		if built := execution.Branch(); built != "" {
			g.checked = true
			if built != g.ref {
				if !g.settled {
					// someone else changed the pipeline at the same moment; restoring would undo their change
					log.Warnf("pipeline %s > ref not restored to '%s', as it was changed to '%s' by someone else meanwhile", fmtx.Quote(g.pipeline.Name), g.restoreTo, built)
					g.settled = true
				}
				return &RefMismatchError{ExecutionID: execution.ID, Requested: g.ref, Built: built}
			}
		}
	}
	if g.over(execution) {
		g.restore()
	}
	return nil
}

// Finish restores the ref when the execution is over, reading it once more, as it may have ended since the last read;
// otherwise it says how to restore the ref later. It works also after an interruption.
func (g *RefGuard) Finish(execution *Execution) {
	if g.settled {
		return
	}
	if execution == nil || !g.over(*execution) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(g.ctx), g.client.CallBudget())
		defer cancel()
		if execution != nil {
			if refreshed, err := g.client.Execution(ctx, g.pipeline, execution.ID); err == nil {
				execution = refreshed
			}
		}
	}
	if execution != nil && g.over(*execution) {
		g.restore()
	}
	if g.settled {
		return
	}
	if g.failure != nil && execution != nil && g.over(*execution) {
		g.settle(*execution)
		return
	}
	if g.failure != nil {
		log.Errorf("pipeline %s > cannot restore ref '%s': %s; %s", fmtx.Quote(g.pipeline.Name), g.restoreTo, g.failure, RestoreRefHint(g.restoreTo))
		return
	}
	log.Warnf("pipeline %s > ref not restored to '%s', as the execution still runs and Cloud Manager refuses pipeline changes until it ends; %s", fmtx.Quote(g.pipeline.Name), g.restoreTo, RestoreRefHint(g.restoreTo))
}

// Restored tells whether the ref was put back.
func (g *RefGuard) Restored() bool { return g.restored }

// Err tells that the ref could not be restored after the execution ended, so the pipeline still builds the temporary ref.
func (g *RefGuard) Err() error { return g.err }

// settle judges a restore refused after the execution ended. A newer execution holding the pipeline was started on purpose,
// e.g. by another job of the same workflow, and restores the ref itself when run with '--ref-restore', so the ref is left
// to it; any other failure leaves the pipeline at the temporary ref, which is an error.
func (g *RefGuard) settle(execution Execution) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(g.ctx), g.client.CallBudget())
	defer cancel()
	if holder, err := g.client.CurrentExecution(ctx, g.pipeline); err == nil && holder != nil && holder.ID != execution.ID {
		log.Warnf("pipeline %s > ref not restored to '%s', as execution '%s' (started by %s) builds '%s' since and holds the pipeline; "+
			"it restores the ref when run with '--ref-restore', otherwise %s",
			fmtx.Quote(g.pipeline.Name), g.restoreTo, holder.ID, holder.StartedBy(), buildingRef(*holder, g.pipeline), RestoreRefHint(g.restoreTo))
		g.settled, g.failure = true, nil
		return
	}
	g.err = &RefRestoreError{Pipeline: g.pipeline.Name, ExecutionID: execution.ID, Status: execution.Status, Ref: g.ref, RestoreTo: g.restoreTo, Cause: g.failure}
}

func (g *RefGuard) over(execution Execution) bool {
	return lo.Contains(g.statuses.Terminal, execution.Status)
}

// RestoreRefHint says how to point a pipeline back at ref by hand, as no command changes a ref without starting a build.
func RestoreRefHint(ref string) string {
	return fmt.Sprintf("point it back at '%s' in Cloud Manager, or with '--ref %s' on the next run", ref, ref)
}

// restore tries to put the ref back; a failure is kept and tried again on the next read and in Finish.
func (g *RefGuard) restore() {
	if g.settled {
		return
	}
	restored, err := restoreRef(g.ctx, g.client, g.pipeline, g.ref, g.restoreTo)
	if err != nil {
		if g.failure == nil {
			log.Warnf("pipeline %s > cannot restore ref '%s' yet, trying again: %s", fmtx.Quote(g.pipeline.Name), g.restoreTo, err)
		}
		g.failure = err
		return
	}
	g.settled, g.restored, g.failure = true, restored, nil
}
