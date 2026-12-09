package cm

import (
	"fmt"
	"strings"
)

// Until modes of awaiting an execution.
const (
	UntilFinished      = "finished"
	UntilWaiting       = "waiting"
	UntilStep          = "step"
	UntilStepFinished  = "step-finished"
	UntilDeployCommand = "deploy-command"
)

// ExecutionUntil is what an execution is awaited for, parsed from '--until'.
type ExecutionUntil struct {
	Mode string
	// Step selects the step of 'step' and 'step-finished', e.g. 'deploy:stage'.
	Step StepSelector
	// CommandType and CommandInstance select an AMS deploy command, e.g. 'detach:dispatcher2'.
	CommandType     string
	CommandInstance string
}

// ParseExecutionUntil reads 'finished', 'waiting', 'step=<action>[:<environmentType>]', 'step-finished=…' or 'deploy-command=<type>:<instance>'.
func ParseExecutionUntil(value string) (ExecutionUntil, error) {
	mode, selector, _ := strings.Cut(value, "=")
	switch mode {
	case UntilFinished, UntilWaiting:
		if selector != "" {
			return ExecutionUntil{}, fmt.Errorf("'--until %s' takes no selector", mode)
		}
		return ExecutionUntil{Mode: mode}, nil
	case UntilStep, UntilStepFinished:
		step, err := ParseStepSelector(selector)
		if err != nil {
			return ExecutionUntil{}, fmt.Errorf("'--until %s=<action>[:<environmentType>]' needs a step action, e.g. 'deploy:stage'", mode)
		}
		return ExecutionUntil{Mode: mode, Step: step}, nil
	case UntilDeployCommand:
		commandType, instance, ok := strings.Cut(selector, ":")
		if !ok || commandType == "" || instance == "" {
			return ExecutionUntil{}, fmt.Errorf("'--until %s=<type>:<instance>' needs a command type and instance, e.g. 'detach:dispatcher2'", mode)
		}
		return ExecutionUntil{Mode: mode, CommandType: commandType, CommandInstance: instance}, nil
	default:
		return ExecutionUntil{}, fmt.Errorf("'--until' must be one of: %s, %s, %s=<step>, %s=<step>, %s=<type>:<instance>", UntilFinished, UntilWaiting, UntilStep, UntilStepFinished, UntilDeployCommand)
	}
}

func (u ExecutionUntil) String() string {
	switch u.Mode {
	case UntilStep, UntilStepFinished:
		return u.Mode + "=" + u.Step.String()
	case UntilDeployCommand:
		return u.Mode + "=" + u.CommandType + ":" + u.CommandInstance
	default:
		return u.Mode
	}
}
