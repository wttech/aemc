package cm

import (
	"fmt"
	"strings"

	"github.com/samber/lo"
)

// Pipeline execution modes. An emergency execution skips the security and performance tests of a production pipeline
// (the stage tests of a stage-only or production-only one); Adobe enables it per program.
const (
	ModeNormal    = "NORMAL"
	ModeEmergency = "EMERGENCY"
)

// ModeValues are the modes as the CLI takes them.
func ModeValues() []string {
	return []string{ModeName(ModeNormal), ModeName(ModeEmergency)}
}

// ParseMode reads a mode as the CLI takes it, e.g. 'emergency'.
func ParseMode(value string) (string, error) {
	if !lo.Contains(ModeValues(), value) {
		return "", fmt.Errorf("must be one of: %s", strings.Join(ModeValues(), ", "))
	}
	return strings.ToUpper(value), nil
}

// ModeName is a mode as the CLI and messages name it, e.g. 'emergency'.
func ModeName(mode string) string {
	return strings.ToLower(mode)
}

// otherMode tells whether the execution runs in another mode than asked; never when no mode is asked or the execution tells none.
func otherMode(execution Execution, mode string) bool {
	return mode != "" && execution.Mode != "" && execution.Mode != mode
}
