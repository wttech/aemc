package pkg

import (
	"context"
	"fmt"
	"net/http"
	"time"

	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/cm"
	"github.com/wttech/aemc/pkg/common/fmtx"
	"github.com/wttech/aemc/pkg/devconsole"
	"github.com/wttech/aemc/pkg/rde"
)

// RDESettings say how an RDE is awaited, after 'cm.rde.*'.
func (m *CloudManager) RDESettings() rde.Settings {
	cv := m.aem.config.Values()
	return rde.Settings{
		Interval:       cv.GetDuration("cm.rde.interval"),
		RetryAfterMax:  cv.GetDuration("cm.rde.retry_after_max"),
		LogWait:        cv.GetDuration("cm.rde.update_log_wait"),
		LogInterval:    cv.GetDuration("cm.rde.log_interval"),
		RestartSettle:  cv.GetDuration("cm.rde.restart_settle"),
		RequestTimeout: cv.GetDuration("cm.api.timeout"),
		Statuses: devconsole.UpdateStatuses{
			Pending: cv.GetStringSlice("cm.rde.update.status.pending"),
			Success: cv.GetStringSlice("cm.rde.update.status.success"),
			Staged:  cv.GetStringSlice("cm.rde.update.status.staged"),
			Failure: cv.GetStringSlice("cm.rde.update.status.failure"),
		},
		BusyReasons: cv.GetStringSlice("cm.rde.busy_reasons"),
	}
}

// FindRDE finds the Rapid Development Environment named or identified by ref in a program, or the default one, and reaches its
// AEM Developer Console API on its author host with the Cloud Manager credentials.
func (m *CloudManager) FindRDE(ctx context.Context, programRef, ref string) (*cm.Client, *cm.Environment, *rde.RDE, error) {
	client, environment, err := m.FindEnvironment(ctx, programRef, ref)
	if err != nil {
		return nil, nil, nil, err
	}
	if environment.Type != cm.EnvironmentRDE {
		return nil, nil, nil, fmt.Errorf("environment %s is of type '%s', not a Rapid Development Environment ('%s')", fmtx.Quote(environment.Name), environment.Type, cm.EnvironmentRDE)
	}
	author, err := client.AuthorURL(*environment)
	if err != nil {
		return nil, nil, nil, err
	}
	transport, err := m.transport()
	if err != nil {
		return nil, nil, nil, err
	}
	cv := m.aem.config.Values()
	timeout := cv.GetDuration("cm.api.timeout")
	return client, environment, &rde.RDE{
		Name: environment.Name,
		Client: &devconsole.Client{
			BaseURL: author + cv.GetString("instance.cloud.devconsole.path"),
			HTTP:    &http.Client{Transport: transport, Timeout: timeout},
			States:  devconsoleStates(cv),
		},
		Upload:   &http.Client{},
		Settings: m.RDESettings(),
	}, nil
}

// ResetRDE resets a Rapid Development Environment through Cloud Manager, removing what was installed, and awaits it ready.
// The environment must be ready to take it; a reset is not repeated after a failure, as it may have started.
func (m *CloudManager) ResetRDE(ctx context.Context, client *cm.Client, environment cm.Environment, timeout time.Duration) (*cm.Environment, error) {
	settings := m.EnvironmentSettings()
	settings.Interval = m.aem.config.Values().GetDuration("cm.rde.interval")
	read := func(ctx context.Context) (*cm.Environment, error) {
		return cm.Read[cm.Environment](ctx, client, environment.Links)
	}
	ready, err := cm.AwaitEnvironment(ctx, environment.Name, read, settings, timeout)
	if err != nil {
		return ready, err
	}
	log.Infof("environment %s > resetting", fmtx.Quote(environment.Name))
	if err := client.ResetEnvironment(ctx, environment); err != nil {
		return nil, err
	}
	return cm.AwaitEnvironmentChange(ctx, environment.Name, read, settings, m.RDESettings().RestartSettle, timeout)
}
