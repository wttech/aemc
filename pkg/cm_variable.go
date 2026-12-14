package pkg

import (
	"context"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/samber/lo"
	"github.com/wttech/aemc/pkg/cm"
)

// VariableSettings say how variable changes are awaited, after 'cm.environment.*'.
func (m *CloudManager) VariableSettings() cm.VariableSettings {
	cv := m.aem.config.Values()
	return cm.VariableSettings{
		Interval:       cv.GetDuration("cm.environment.interval"),
		Pending:        cv.GetStringSlice("cm.environment.variable.status.pending"),
		Failure:        cv.GetStringSlice("cm.environment.variable.status.failure"),
		Deleted:        cv.GetStringSlice("cm.environment.variable.status.deleted"),
		RequestTimeout: cv.GetDuration("cm.api.timeout"),
	}
}

// EnvironmentVariables finds the environment named or identified by ref in a program, or the default one, as a variable scope.
func (m *CloudManager) EnvironmentVariables(ctx context.Context, programRef, ref string) (*cm.Client, cm.VariableScope, error) {
	client, environment, err := m.FindEnvironment(ctx, programRef, ref)
	if err != nil {
		return nil, cm.VariableScope{}, err
	}
	return client, cm.VariableScope{Kind: "environment", Name: environment.Name, Links: environment.Links, Environment: environment}, nil
}

// PipelineVariables finds the pipeline named or identified by ref in a program, or the default one, as a variable scope.
func (m *CloudManager) PipelineVariables(ctx context.Context, programRef, ref string) (*cm.Client, cm.VariableScope, error) {
	client, _, pipeline, err := m.FindPipeline(ctx, programRef, ref)
	if err != nil {
		return nil, cm.VariableScope{}, err
	}
	return client, cm.VariableScope{Kind: "pipeline", Name: pipeline.Name, Links: pipeline.Links, DefaultService: cm.PipelineDefaultService}, nil
}

// ApplyVariables sends the changes of a plan in one request and returns the variables as listed afterwards; with await,
// once every change is applied. An environment must be ready to take a change. A plan without changes sends nothing.
func (m *CloudManager) ApplyVariables(ctx context.Context, client *cm.Client, scope cm.VariableScope, plan cm.VariablePlan, await bool, timeout time.Duration) ([]cm.Variable, error) {
	list := func(ctx context.Context) ([]cm.Variable, error) { return client.Variables(ctx, scope.Links) }
	if len(plan.Changes) == 0 {
		return list(ctx)
	}
	read := list
	if scope.Environment != nil {
		settings := m.EnvironmentSettings()
		if err := cm.CheckTakesVariables(*scope.Environment, settings); err != nil {
			return nil, err
		}
		// an environment whose update failed leaves its variables pending for good, so it ends the wait
		read = func(ctx context.Context) ([]cm.Variable, error) {
			environment, err := cm.Read[cm.Environment](ctx, client, scope.Environment.Links)
			if err != nil {
				return nil, err
			}
			if lo.Contains(settings.Failure, environment.Status) {
				return nil, &cm.EnvironmentFailedError{Environment: *environment}
			}
			return list(ctx)
		}
	}
	if err := client.SetVariables(ctx, scope.Links, plan.Changes); err != nil {
		return nil, err
	}
	if await {
		return cm.AwaitVariables(ctx, scope.String(), read, plan.Changes, m.VariableSettings(), timeout)
	}
	return read(ctx)
}

// redactCloudManagerRequestLog hides the credentials and the values of secret variables in the debug log.
func redactCloudManagerRequestLog(log *resty.RequestLog) error {
	log.Body = cm.RedactSecretValues(log.Body)
	return redactRequestLog(log)
}
