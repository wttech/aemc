package pkg

import (
	"context"

	"github.com/wttech/aemc/pkg/cm"
)

// EnvironmentLogReader reads environment logs with the configured timeout and interval, after 'cm.environment.log.*'.
func (m *CloudManager) EnvironmentLogReader() cm.LogReader {
	cv := m.aem.config.Values()
	return cm.NewLogReader(cv.GetDuration("cm.environment.log.timeout"), cv.GetDuration("cm.environment.log.interval"))
}

// EnvironmentLogs finds the environment named or identified by ref in a program, or the default one, to read its logs.
// The environment is read through its own link, as only that answer lists the logs it keeps.
func (m *CloudManager) EnvironmentLogs(ctx context.Context, programRef, ref string) (cm.EnvironmentLogs, error) {
	client, listed, err := m.FindEnvironment(ctx, programRef, ref)
	if err != nil {
		return cm.EnvironmentLogs{}, err
	}
	environment, err := cm.Read[cm.Environment](ctx, client, listed.Links)
	if err != nil {
		return cm.EnvironmentLogs{}, err
	}
	return cm.EnvironmentLogs{Client: client, Reader: m.EnvironmentLogReader(), Environment: *environment, Ready: m.EnvironmentSettings().Ready}, nil
}
