package devconsole

import (
	"fmt"
	"strings"
)

// One line per item in text output; JSON and YAML carry every field.

func (a Artifact) MarshalText() string {
	return fmt.Sprintf("%s '%s' on %s (%s)", a.Type, a.Label(), a.Service, a.ID)
}

func (u Update) MarshalText() string {
	text := fmt.Sprintf("update '%s': %s, status %s", u.ID, u.Label(), u.Status)
	if received := u.Timestamps["received"]; received != "" {
		text += ", received " + received
	}
	if u.User != "" {
		text += ", by " + u.User
	}
	if len(u.Logs) > 0 {
		text += "\n  " + strings.Join(u.Logs, "\n  ")
	}
	return text
}
