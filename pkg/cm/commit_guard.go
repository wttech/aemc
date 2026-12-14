package cm

import (
	"strings"
)

// CommitGuard checks that an awaited execution builds the requested git commit, e.g. the one 'repository publish' pushed.
// A pipeline builds the tip of its branch, so another commit means a newer one was pushed meanwhile and superseded the requested one.
type CommitGuard struct {
	commit  string
	checked bool
}

// NewCommitGuard guards commit, given in full or abbreviated.
func NewCommitGuard(commit string) *CommitGuard {
	return &CommitGuard{commit: commit}
}

// Watch is an AwaitOptions.Watch.
func (g *CommitGuard) Watch(execution Execution) error {
	if g.checked {
		return nil
	}
	built := execution.CommitID()
	if built == "" {
		return nil
	}
	g.checked = true
	if !SameCommit(built, g.commit) {
		return &CommitMismatchError{ExecutionID: execution.ID, Requested: g.commit, Built: built}
	}
	return nil
}

// SameCommit tells whether two commit names, full or abbreviated (at least 7 characters), name the same commit.
func SameCommit(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	if len(a) < 7 || len(b) < 7 {
		return a == b
	}
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}
