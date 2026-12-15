package rde

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/cm"
	"github.com/wttech/aemc/pkg/devconsole"
)

// Services of an RDE that artifacts are installed on and logs are read from.
var Services = []string{"author", "publish"}

// Settings say how an RDE is awaited.
type Settings struct {
	Interval       time.Duration // between two reads of an update or the release, when the API names no time
	RetryAfterMax  time.Duration // the longest wait the API's Retry-After is followed with
	LogWait        time.Duration // how long the log of an applied update may be missing
	LogInterval    time.Duration // between two reads of a log tail
	RestartSettle  time.Duration // how long a release still running after a restart is not taken as restarted
	RequestTimeout time.Duration
	Statuses       devconsole.UpdateStatuses
	BusyReasons    []string // what the API answers when it refuses a change as another one is being applied
}

// RDE is one Rapid Development Environment, reached through its AEM Developer Console API.
type RDE struct {
	Name     string // as Cloud Manager names the environment
	Client   *devconsole.Client
	Upload   *http.Client // to the signed Azure Files address of an upload and to download artifacts; carries no credentials
	Settings Settings
}

// Status reads what the RDE has installed.
func (r RDE) Status(ctx context.Context) (*devconsole.Artifacts, error) {
	artifacts, err := r.Client.Artifacts(ctx)
	if err != nil {
		return nil, r.wrap(err)
	}
	return artifacts, nil
}

// History lists the updates applied so far.
func (r RDE) History(ctx context.Context) (string, []devconsole.Update, error) {
	status, updates, err := r.Client.Updates(ctx)
	if err != nil {
		return "", nil, r.wrap(err)
	}
	return status, updates, nil
}

// Update reads one update with its log.
func (r RDE) Update(ctx context.Context, id string) (*devconsole.Update, error) {
	step, err := r.Client.Update(ctx, devconsole.ID(id))
	if devconsole.HasStatus(err, http.StatusNotFound) {
		return nil, fmt.Errorf("RDE %s has no update '%s'", r.Name, id)
	}
	if err != nil {
		return nil, r.wrap(err)
	}
	if step.Update == nil {
		return nil, fmt.Errorf("RDE %s answered update '%s' without its state; Adobe may have changed the API", r.Name, id)
	}
	update := *step.Update
	update.Logs, err = r.Client.UpdateLog(ctx, update.ID)
	if err != nil && !devconsole.HasStatus(err, http.StatusNotFound) {
		return &update, r.wrap(err)
	}
	return &update, nil
}

// InstallOptions say where and how an artifact is installed.
type InstallOptions struct {
	Service string // author or publish; empty for both
	Force   bool   // install even while the RDE waits for the upload of an earlier installation
	Timeout time.Duration
}

// Install uploads an artifact and awaits its update; a failed update is an *UpdateFailedError, a busy RDE a *BusyError.
func (r RDE) Install(ctx context.Context, source Source, opts InstallOptions) (*devconsole.Update, error) {
	request := devconsole.UpdateRequest{
		Service:     opts.Service,
		FileSize:    source.Size,
		Type:        source.Type,
		Metadata:    devconsole.UpdateMetadata{Name: source.Name},
		ContentPath: source.ContentPath,
		Force:       opts.Force,
	}
	id, address, err := r.Client.CreateUpdate(ctx, request)
	if err != nil {
		return nil, r.wrap(err)
	}
	log.Infof("RDE %s > update '%s' > uploading %s '%s' (%d bytes)", r.Name, id, source.Type, source.Name, source.Size)
	if err := upload(ctx, address, source.Path, r.Upload); err != nil {
		return nil, fmt.Errorf("RDE %s > update '%s' > %w", r.Name, id, err)
	}
	log.Infof("RDE %s > update '%s' > applying", r.Name, id)
	step, err := r.Client.ApplyUpdate(ctx, id)
	if err != nil {
		return nil, r.wrap(err)
	}
	return r.complete(ctx, id, step, opts.Timeout)
}

// DeleteOptions select the installed artifacts to delete.
type DeleteOptions struct {
	Service string // author or publish; empty for both
	Type    string // osgi-bundle or osgi-config; empty for both
	Force   bool
	Timeout time.Duration
}

// Delete removes every installed artifact ref names, as a bundle symbolic name (optionally with '-<version>') or a configuration PID.
// Nothing installed matching ref is not an error: there is nothing to delete, and no update.
func (r RDE) Delete(ctx context.Context, ref string, opts DeleteOptions) ([]devconsole.Update, error) {
	status, err := r.Status(ctx)
	if err != nil {
		return nil, err
	}
	matched := lo.Filter(status.Items, func(a devconsole.Artifact, _ int) bool {
		return a.Matches(ref) && (opts.Service == "" || a.Service == opts.Service) && (opts.Type == "" || a.Type == opts.Type)
	})
	var updates []devconsole.Update
	for _, artifact := range matched {
		log.Infof("RDE %s > deleting %s '%s' on %s", r.Name, artifact.Type, artifact.Label(), artifact.Service)
		step, err := r.Client.DeleteArtifact(ctx, artifact.ID, opts.Force)
		if err != nil {
			return updates, r.wrap(err)
		}
		if step.Update == nil || step.Update.ID == "" {
			return updates, fmt.Errorf("RDE %s answered deleting '%s' without an update ID; Adobe may have changed the API", r.Name, artifact.Label())
		}
		update, err := r.complete(ctx, step.Update.ID, step, opts.Timeout)
		if update != nil {
			updates = append(updates, *update)
		}
		if err != nil {
			return updates, err
		}
	}
	return updates, nil
}

// complete awaits an update, reads its log and judges its final status.
func (r RDE) complete(ctx context.Context, id devconsole.ID, step *devconsole.UpdateStep, timeout time.Duration) (*devconsole.Update, error) {
	update, err := r.awaitUpdate(ctx, id, step, timeout)
	if err != nil {
		return update, err
	}
	update.Logs = r.updateLog(ctx, *update)
	for _, line := range update.Logs {
		log.Infof("RDE %s > update '%s' > %s", r.Name, id, line)
	}
	statuses := r.Settings.Statuses
	switch {
	case lo.Contains(statuses.Failure, update.Status):
		return update, &UpdateFailedError{RDE: r.Name, Update: *update}
	case lo.Contains(statuses.Staged, update.Status):
		log.Warnf("RDE %s > update '%s' > %s: it applies after a restart ('aem cloudmanager rde restart')", r.Name, id, update.Status)
	case !lo.Contains(statuses.Success, update.Status):
		// a status no set names may be a new failure, so it never passes as success
		return update, fmt.Errorf("RDE %s > update '%s' > ended with the unknown status '%s'; check its log with 'aem cloudmanager rde history --update %s' and name the status in 'cm.rde.update.status.*'", r.Name, id, update.Status, id)
	}
	return update, nil
}

// awaitUpdate reads an update while the API asks to come back later (Retry-After) or names it pending.
func (r RDE) awaitUpdate(ctx context.Context, id devconsole.ID, step *devconsole.UpdateStep, timeout time.Duration) (*devconsole.Update, error) {
	deadline := time.Now().Add(timeout)
	reported := ""
	for {
		pending := step.RetryAfter > 0 || step.Update == nil || lo.Contains(r.Settings.Statuses.Pending, step.Update.Status)
		if step.Update != nil && step.Update.Status != reported {
			log.Infof("RDE %s > update '%s' > %s", r.Name, id, step.Update.Status)
			reported = step.Update.Status
		}
		if !pending {
			return step.Update, nil
		}
		if !time.Now().Before(deadline) {
			return step.Update, &cm.AwaitTimeoutError{What: fmt.Sprintf("update '%s' of RDE %s applied", id, r.Name), Timeout: timeout}
		}
		wait := lo.Ternary(step.RetryAfter > 0, min(step.RetryAfter, r.Settings.RetryAfterMax), r.Settings.Interval)
		if err := pause(ctx, min(wait, time.Until(deadline))); err != nil {
			return step.Update, &UpdateInterruptedError{RDE: r.Name, ID: string(id)}
		}
		next, err := r.Client.Update(ctx, id)
		switch {
		case err == nil:
			step = next
		case ctx.Err() != nil:
			return step.Update, &UpdateInterruptedError{RDE: r.Name, ID: string(id)}
		case transient(err):
			log.Warnf("RDE %s > update '%s' > cannot read it, trying again: %s", r.Name, id, err)
		default:
			return step.Update, r.wrap(err)
		}
	}
}

// updateLog reads the log of an applied update; it may appear only a while later, e.g. for a dispatcher configuration
// (Adobe behavior rde-update-log-late).
func (r RDE) updateLog(ctx context.Context, update devconsole.Update) []string {
	deadline := time.Now().Add(r.Settings.LogWait)
	for {
		lines, err := r.Client.UpdateLog(ctx, update.ID)
		if err == nil {
			return lines
		}
		if !devconsole.HasStatus(err, http.StatusNotFound) && !transient(err) {
			log.Warnf("RDE %s > update '%s' > cannot read its log: %s", r.Name, update.ID, err)
			return nil
		}
		if !time.Now().Before(deadline) || pause(ctx, r.Settings.Interval) != nil {
			log.Warnf("RDE %s > update '%s' > its log is not available yet; read it later with 'aem cloudmanager rde history --update %s'", r.Name, update.ID, update.ID)
			return nil
		}
	}
}

// Release reads the state of the RDE's release.
func (r RDE) Release(ctx context.Context) (*devconsole.Release, error) {
	release, err := r.Client.Status(ctx)
	if err != nil {
		return nil, r.wrap(err)
	}
	return release, nil
}

// Restart restarts the author and publish services and awaits them running.
func (r RDE) Restart(ctx context.Context, timeout time.Duration) error {
	log.Infof("RDE %s > restarting", r.Name)
	if err := r.Client.Restart(ctx); err != nil {
		return r.wrap(err)
	}
	return r.AwaitRestarted(ctx, timeout)
}

// ResetRuntime resets the RDE through its own API, keeping its content or rebuilding its base repository, and awaits it running.
func (r RDE) ResetRuntime(ctx context.Context, keepMutableContent, force bool, timeout time.Duration) error {
	log.Infof("RDE %s > resetting (keep mutable content: %t, force: %t)", r.Name, keepMutableContent, force)
	if err := r.Client.Reset(ctx, keepMutableContent, force); err != nil {
		return r.wrap(err)
	}
	return r.AwaitRestarted(ctx, timeout)
}

// AwaitRestarted awaits the release leaving 'running' and turning 'running' again; the API answers a restart before the release
// reflects it, so a release still running at first is not taken as restarted (Adobe behavior rde-restart-lag).
func (r RDE) AwaitRestarted(ctx context.Context, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	settle := time.Now().Add(r.Settings.RestartSettle)
	left := false
	reported := ""
	for {
		release, err := r.Client.Status(ctx)
		switch {
		case err == nil:
			if release.State != reported {
				log.Infof("RDE %s > release %s", r.Name, release.State)
				reported = release.State
			}
			left = left || !release.Running()
			if release.Running() && (left || !time.Now().Before(settle)) {
				return nil
			}
		case ctx.Err() != nil:
			return fmt.Errorf("awaiting RDE %s interrupted; it goes on restarting", r.Name)
		case transient(err):
			log.Warnf("RDE %s > cannot read the release, trying again: %s", r.Name, err)
		default:
			return r.wrap(err)
		}
		if !time.Now().Before(deadline) {
			return &cm.AwaitTimeoutError{What: fmt.Sprintf("RDE %s running", r.Name), Timeout: timeout}
		}
		if err := pause(ctx, min(r.Settings.Interval, time.Until(deadline))); err != nil {
			return fmt.Errorf("awaiting RDE %s interrupted; it goes on restarting", r.Name)
		}
	}
}

// wrap names the RDE in an API error and tells a busy RDE apart.
func (r RDE) wrap(err error) error {
	if devconsole.Busy(err, r.Settings.BusyReasons) {
		return &BusyError{RDE: r.Name, Cause: err}
	}
	return fmt.Errorf("RDE %s > %w", r.Name, err)
}

// transient tells an error worth trying again: a network failure or an overloaded API.
func transient(err error) bool {
	var apiErr *devconsole.APIError
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode == http.StatusTooManyRequests || apiErr.StatusCode >= 500
	}
	return !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
}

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

// UpdateFailedError tells that an update ended failed.
type UpdateFailedError struct {
	RDE    string
	Update devconsole.Update
}

func (e *UpdateFailedError) Error() string {
	message := fmt.Sprintf("RDE %s > update '%s' (%s) failed", e.RDE, e.Update.ID, e.Update.Label())
	if len(e.Update.Logs) > 0 {
		message += ": " + e.Update.Logs[len(e.Update.Logs)-1]
	}
	return message
}

func (e *UpdateFailedError) ExitStatus() string { return cm.ExitStatusFailed }

// BusyError tells that the RDE refused a change as it applies another one.
type BusyError struct {
	RDE   string
	Cause error
}

func (e *BusyError) Error() string {
	reason := "busy"
	var apiErr *devconsole.APIError
	if errors.As(e.Cause, &apiErr) {
		reason = strings.TrimSpace(apiErr.Body)
	}
	return fmt.Sprintf("RDE %s is busy applying another update (%s); try again once it is done, or use '--force' when it waits for an upload that will not come", e.RDE, reason)
}

func (e *BusyError) Unwrap() error { return e.Cause }

func (e *BusyError) ExitStatus() string { return cm.ExitStatusBusy }

// UpdateInterruptedError tells that awaiting an update was stopped; the update goes on in the RDE.
type UpdateInterruptedError struct {
	RDE string
	ID  string
}

func (e *UpdateInterruptedError) Error() string {
	return fmt.Sprintf("awaiting update '%s' of RDE %s interrupted; it goes on in the RDE, check it with 'aem cloudmanager rde history --update %s'", e.ID, e.RDE, e.ID)
}
