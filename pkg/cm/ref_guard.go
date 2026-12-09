package cm

import (
	"context"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
)

// RefGuard checks that an awaited execution builds the requested ref and, when asked, points the pipeline back at another ref
// once the build step has taken the code, not earlier, as the build reads the pipeline's ref when it starts.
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
}

// NewRefGuard guards ref; with restoreTo non-empty, the pipeline is pointed back at it after the build.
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
func (g *RefGuard) Finish(execution *Execution) {
	if g.settled {
		return
	}
	if execution == nil || !g.built(*execution) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(g.ctx), g.client.CallBudget())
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

func (g *RefGuard) built(execution Execution) bool {
	if lo.Contains(g.statuses.Terminal, execution.Status) {
		return true
	}
	build, ok := lo.Find(execution.Steps(), func(step StepState) bool { return step.Action == ActionBuild })
	return ok && (lo.Contains(g.statuses.StepSuccess, build.Status) || lo.Contains(g.statuses.StepFailure, build.Status))
}

// restore tries to put the ref back; a failure is kept and tried again on the next read and in Finish.
func (g *RefGuard) restore() {
	if g.settled {
		return
	}
	restored, err := restoreRef(g.ctx, g.client, g.pipeline, g.ref, g.restoreTo)
	if err != nil {
		if g.failure == nil {
			log.Warnf("pipeline '%s' > cannot restore ref '%s' yet, trying again: %s", g.pipeline.Name, g.restoreTo, err)
		}
		g.failure = err
		return
	}
	g.settled, g.restored, g.failure = true, restored, nil
}
