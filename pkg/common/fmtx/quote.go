package fmtx

import "strings"

// Quote wraps a name in single quotes, as messages do, or in double quotes when the name holds a single quote itself.
func Quote(name string) string {
	if strings.Contains(name, "'") {
		return `"` + name + `"`
	}
	return "'" + name + "'"
}
