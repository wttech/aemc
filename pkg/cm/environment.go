package cm

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
)

// EnvironmentSettings say how environments are awaited.
type EnvironmentSettings struct {
	Interval       time.Duration
	Ready          []string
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
		case !Transient(err):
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
