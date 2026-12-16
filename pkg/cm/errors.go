package cm

import (
	"fmt"
	"time"

	"github.com/samber/lo"
	"github.com/wttech/aemc/pkg/common/fmtx"
)

// Exit statuses of Cloud Manager commands, beyond success and a plain error; the CLI maps them to exit codes.
const (
	ExitStatusFailed    = "failed"
	ExitStatusCancelled = "cancelled"
	ExitStatusTimeout   = "timeout"
	ExitStatusBusy      = "busy"
)

// ExitStatusError is an error with a machine-readable status, so a pipeline can tell a failed release from a timeout or a busy pipeline.
type ExitStatusError interface {
	error
	ExitStatus() string
}

// ExecutionEndedError tells that an execution ended without meeting what was awaited.
type ExecutionEndedError struct {
	Execution Execution
	Cancelled bool
	Step      *StepState // the step that failed, when known
	Awaited   ExecutionUntil
}

func (e *ExecutionEndedError) Error() string {
	message := fmt.Sprintf("execution '%s' ended with status '%s'", e.Execution.ID, e.Execution.Status)
	if e.Awaited.Mode != "" && e.Awaited.Mode != UntilFinished {
		message += fmt.Sprintf(" without reaching '%s'", e.Awaited)
	}
	if e.Step != nil {
		message += fmt.Sprintf("; step '%s' is '%s'", e.Step.Label(), e.Step.Status)
	}
	return message
}

func (e *ExecutionEndedError) ExitStatus() string {
	return lo.Ternary(e.Cancelled, ExitStatusCancelled, ExitStatusFailed)
}

// AwaitTimeoutError tells that a wait ran out of time.
type AwaitTimeoutError struct {
	What    string
	Timeout time.Duration
	Cause   error // the last failure to read the state, when reading failed until the end
}

func (e *AwaitTimeoutError) Error() string {
	message := fmt.Sprintf("%s not reached within %s", e.What, e.Timeout)
	if e.Cause != nil {
		message += fmt.Sprintf("; last attempt to read the state failed: %s", e.Cause)
	}
	return message
}

func (e *AwaitTimeoutError) Unwrap() error { return e.Cause }

// AwaitInterruptedError tells that a wait was stopped, e.g. by a cancelled CI job; the execution goes on in Cloud Manager.
type AwaitInterruptedError struct {
	ExecutionID string
}

func (e *AwaitInterruptedError) Error() string {
	return fmt.Sprintf("awaiting execution '%s' interrupted; it keeps running in Cloud Manager, follow it again with 'aem cloudmanager execution await --execution %s'", e.ExecutionID, e.ExecutionID)
}

func (e *AwaitTimeoutError) ExitStatus() string { return ExitStatusTimeout }

// PipelineBusyError tells that a pipeline already runs an execution, and why it is not followed.
type PipelineBusyError struct {
	Pipeline  string
	Execution *Execution
	Reason    string
	// Refusal is Cloud Manager's answer to a start it refused while no execution runs, e.g. as an environment is updating (Adobe behavior cm-start-refused-idle)
	Refusal error
}

func (e *PipelineBusyError) Error() string {
	if e.Execution == nil && e.Refusal != nil {
		return fmt.Sprintf("pipeline %s cannot start an execution now, although none runs: %s; try again later, e.g. once its environment is ready ('aem cloudmanager environment await')", fmtx.Quote(e.Pipeline), e.Refusal)
	}
	message := fmt.Sprintf("pipeline %s is busy", fmtx.Quote(e.Pipeline))
	if e.Execution != nil {
		message += fmt.Sprintf(" with execution '%s' (%s)", e.Execution.ID, e.Execution.Status)
	}
	if e.Reason != "" {
		return message + ", not followed as " + e.Reason
	}
	return message + "; use '--if-busy wait' to start once it has ended, '--if-busy attach-own' to follow it when these credentials started it, or '--if-busy attach' in any case"
}

func (e *PipelineBusyError) ExitStatus() string { return ExitStatusBusy }

// RefRestoreError tells that the execution ended but the pipeline could not be pointed back at the ref to restore,
// so it still builds the temporary ref and later commits to the usual branch build nothing.
type RefRestoreError struct {
	Pipeline    string
	ExecutionID string
	Status      string
	Ref         string
	RestoreTo   string
	Cause       error
}

func (e *RefRestoreError) Error() string {
	return fmt.Sprintf("execution '%s' is %s, but pipeline %s still builds '%s': cannot restore ref '%s': %s; %s",
		e.ExecutionID, e.Status, fmtx.Quote(e.Pipeline), e.Ref, e.RestoreTo, e.Cause, RestoreRefHint(e.RestoreTo))
}

func (e *RefRestoreError) Unwrap() error { return e.Cause }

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

// CommitMismatchError tells that an execution builds another commit than requested: a newer one pushed to the branch meanwhile superseded it.
type CommitMismatchError struct {
	ExecutionID string
	Requested   string
	Built       string
}

func (e *CommitMismatchError) Error() string {
	return fmt.Sprintf("execution '%s' builds commit '%s' instead of the requested '%s', which was superseded by a newer push to the branch", e.ExecutionID, e.Built, e.Requested)
}

func (e *CommitMismatchError) ExitStatus() string { return ExitStatusFailed }

// StepNotRunningError tells that no step runs to cancel yet, e.g. right after the start or between two steps.
type StepNotRunningError struct {
	ExecutionID string
	Step        string // the named step, when one was named
}

func (e *StepNotRunningError) Error() string {
	if e.Step != "" {
		return fmt.Sprintf("step '%s' of execution '%s' does not run yet, so it cannot be cancelled", e.Step, e.ExecutionID)
	}
	return fmt.Sprintf("execution '%s' runs no step to cancel yet", e.ExecutionID)
}

// DecisionUnknownError tells that a decision was sent, but neither its answer nor the execution could be read to tell whether it arrived.
type DecisionUnknownError struct {
	Step        string
	Decision    string
	ExecutionID string
	Cause       error
}

func (e *DecisionUnknownError) Error() string {
	return fmt.Sprintf("cannot tell whether step '%s' was %s: %s; check with 'aem cloudmanager execution read --execution %s'", e.Step, Decided(e.Decision), e.Cause, e.ExecutionID)
}

func (e *DecisionUnknownError) Unwrap() error { return e.Cause }
