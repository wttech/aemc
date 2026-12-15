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

// EnvironmentSettings say how environments are awaited.
type EnvironmentSettings struct {
	Interval       time.Duration
	Ready          []string
	Failure        []string // an environment that will not become ready by waiting, e.g. after a failed update
	RequestTimeout time.Duration
}

// AwaitEnvironment polls an environment, named for messages, until its status is one of settings.Ready;
// read reads it again, by name or ID, as it may be replaced.
func AwaitEnvironment(ctx context.Context, name string, read func(context.Context) (*Environment, error), settings EnvironmentSettings, timeout time.Duration) (*Environment, error) {
	ready := settings.Ready
	interval := settings.Interval
	deadline := time.Now().Add(timeout)
	reported := ""
	var environment *Environment
	var readErr error
	for {
		readCtx, cancel := readContext(ctx, deadline, settings.RequestTimeout)
		read, err := read(readCtx)
		cancel()
		switch {
		case err == nil:
			environment, readErr, name = read, nil, read.Name
			if lo.Contains(settings.Failure, environment.Status) {
				return environment, &EnvironmentFailedError{Environment: *environment}
			}
			if lo.Contains(ready, environment.Status) {
				log.Infof("environment %s > %s", fmtx.Quote(name), environment.Status)
				return environment, nil
			}
			if environment.Status != reported {
				log.Infof("environment %s > awaiting %s, now %s", fmtx.Quote(name), strings.Join(ready, " or "), environment.Status)
				reported = environment.Status
			}
		case ctx.Err() != nil:
			return environment, fmt.Errorf("awaiting environment %s interrupted", fmtx.Quote(name))
		case !Transient(err):
			return environment, err
		default:
			log.Warnf("environment %s > cannot read it, trying again: %s", fmtx.Quote(name), err)
			readErr = err
		}
		if !time.Now().Before(deadline) {
			return environment, &AwaitTimeoutError{What: fmt.Sprintf("environment %s %s", fmtx.Quote(name), strings.Join(ready, " or ")), Timeout: timeout, Cause: readErr}
		}
		if err := pause(ctx, min(interval, time.Until(deadline))); err != nil {
			return environment, fmt.Errorf("awaiting environment %s interrupted", fmtx.Quote(name))
		}
	}
}

// AwaitEnvironmentChange awaits an environment that was just told to change, e.g. reset: it may still read ready for a moment,
// so a ready status counts only once another status was seen or settle has passed (Adobe behavior cm-rde-reset-lag).
func AwaitEnvironmentChange(ctx context.Context, name string, read func(context.Context) (*Environment, error), settings EnvironmentSettings, settle, timeout time.Duration) (*Environment, error) {
	deadline := time.Now().Add(timeout)
	settled := time.Now().Add(settle)
	for time.Now().Before(settled) {
		readCtx, cancel := readContext(ctx, deadline, settings.RequestTimeout)
		environment, err := read(readCtx)
		cancel()
		switch {
		case err == nil && !lo.Contains(settings.Ready, environment.Status):
			return AwaitEnvironment(ctx, name, read, settings, time.Until(deadline))
		case err != nil && ctx.Err() != nil:
			return nil, fmt.Errorf("awaiting environment %s interrupted", fmtx.Quote(name))
		case err != nil && !Transient(err):
			return nil, err
		}
		if err := pause(ctx, min(settings.Interval, time.Until(settled))); err != nil {
			return nil, fmt.Errorf("awaiting environment %s interrupted", fmtx.Quote(name))
		}
	}
	return AwaitEnvironment(ctx, name, read, settings, time.Until(deadline))
}

// EnvironmentFailedError tells that an environment has a failure status, so it will not become ready by waiting.
type EnvironmentFailedError struct {
	Environment Environment
}

func (e *EnvironmentFailedError) Error() string {
	return fmt.Sprintf("environment %s is %s; it will not become ready by waiting, see its activity in Cloud Manager", fmtx.Quote(e.Environment.Name), e.Environment.Status)
}

func (e *EnvironmentFailedError) ExitStatus() string { return ExitStatusFailed }
