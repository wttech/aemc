package gitx

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// BranchRef is the full ref of a branch.
func BranchRef(branch string) string {
	return "refs/heads/" + branch
}

// CheckBranch tells whether a branch name is valid for git, and refuses one that would read as an option.
func (g Git) CheckBranch(ctx context.Context, branch string) error {
	if branch == "" || strings.HasPrefix(branch, "-") {
		return fmt.Errorf("branch name '%s' is not valid", branch)
	}
	if _, err := g.Run(ctx, "check-ref-format", BranchRef(branch)); err != nil {
		return fmt.Errorf("branch name '%s' is not valid", branch)
	}
	return nil
}

// RemoteTip is the commit a branch of a remote points at; empty when the branch does not exist.
func (g Git) RemoteTip(ctx context.Context, url, branch string) (string, error) {
	output, err := g.Run(ctx, "ls-remote", "--refs", "--", url, BranchRef(branch))
	if err != nil {
		return "", err
	}
	return ParseLsRemote(output, BranchRef(branch)), nil
}

// ParseLsRemote finds the commit of a ref in the output of 'git ls-remote'; empty when the ref is not listed.
func ParseLsRemote(output, ref string) string {
	for _, line := range Lines(output) {
		sha, name, ok := strings.Cut(line, "\t")
		if ok && name == ref {
			return sha
		}
	}
	return ""
}

// FetchTip fetches the latest commit of a remote branch alone, without history, and returns it.
func (g Git) FetchTip(ctx context.Context, url, branch string) (string, error) {
	if _, err := g.Run(ctx, "fetch", "--depth=1", "--no-tags", "--quiet", "--", url, BranchRef(branch)); err != nil {
		return "", err
	}
	return g.RevParse(ctx, "FETCH_HEAD")
}

// RevParse resolves a revision to an object name.
func (g Git) RevParse(ctx context.Context, revision string) (string, error) {
	output, err := g.Run(ctx, "rev-parse", "--verify", "--quiet", revision)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(output), nil
}

// ErrPushRejected tells that a remote refused a push because its branch moved meanwhile, so it can be repeated on the new tip.
var ErrPushRejected = errors.New("push rejected, as the remote branch moved meanwhile")

// Push sends a commit to a remote branch. With lease set, the branch is overwritten only while it still points at
// expected (empty: while it does not exist); otherwise only a fast-forward is accepted.
func (g Git) Push(ctx context.Context, url, commit, branch string, lease bool, expected string) error {
	args := []string{"push", "--porcelain"}
	if lease {
		args = append(args, "--force-with-lease="+BranchRef(branch)+":"+expected)
	}
	args = append(args, "--", url, commit+":"+BranchRef(branch))
	output, err := g.Run(ctx, args...)
	if rejected, reason := ParsePushRejection(output); rejected {
		return fmt.Errorf("%w (%s)", ErrPushRejected, reason)
	}
	return err
}

// ParsePushRejection reads the output of 'git push --porcelain' and tells whether the remote refused the ref because
// it moved: not a fast-forward, or a lease that no longer holds.
func ParsePushRejection(output string) (bool, string) {
	for _, line := range Lines(output) {
		fields := strings.Split(line, "\t")
		if len(fields) < 3 || fields[0] != "!" {
			continue
		}
		summary := fields[2]
		for _, moved := range []string{"non-fast-forward", "fetch first", "stale info"} {
			if strings.Contains(summary, moved) {
				return true, summary
			}
		}
	}
	return false, ""
}
