// Package gitx runs the git binary for what AEM Compose does with git: snapshots of directories and pushes to remotes.
// Only git itself is used, so credential helpers, proxies and certificates configured for git apply as usual.
package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// ErrNotFound tells that the git binary is not installed or not on the PATH.
var ErrNotFound = errors.New("git is not installed or not on the PATH")

// Git runs git commands in a directory.
type Git struct {
	// Dir is the working directory; empty means the current one.
	Dir string
	// Args go before the command, e.g. '-c key=value'.
	Args []string
	// Env is added to the environment of the process.
	Env []string
	// Secrets are replaced with '***' in errors, e.g. a password git echoes in a message.
	Secrets []string
}

// With returns a copy running in dir with extra environment.
func (g Git) With(dir string, env ...string) Git {
	g.Dir = dir
	g.Env = append(append([]string{}, g.Env...), env...)
	return g
}

// Run runs a git command and returns its standard output.
func (g Git) Run(ctx context.Context, args ...string) (string, error) {
	return g.RunInput(ctx, nil, args...)
}

// RunInput runs a git command with standard input.
func (g Git) RunInput(ctx context.Context, stdin io.Reader, args ...string) (string, error) {
	all := append(append([]string{}, g.Args...), args...)
	cmd := exec.CommandContext(ctx, "git", all...)
	cmd.Dir = g.Dir
	cmd.Env = append(os.Environ(), g.Env...)
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", ErrNotFound
		}
		return stdout.String(), &Error{Command: command(args), Stderr: Redact(stderr.String(), g.Secrets), Cause: err}
	}
	return stdout.String(), nil
}

// Error is a failed git command with what git wrote to its error output.
type Error struct {
	Command string
	Stderr  string
	Cause   error
}

func (e *Error) Error() string {
	stderr := strings.TrimSpace(e.Stderr)
	if stderr == "" {
		return fmt.Sprintf("git %s: %s", e.Command, e.Cause)
	}
	return fmt.Sprintf("git %s: %s", e.Command, stderr)
}

func (e *Error) Unwrap() error { return e.Cause }

// Redact replaces each secret in text with '***'.
func Redact(text string, secrets []string) string {
	for _, secret := range secrets {
		if secret != "" {
			text = strings.ReplaceAll(text, secret, "***")
		}
	}
	return text
}

// command names a git command in errors by its subcommand, skipping options given before it.
func command(args []string) string {
	for i := 0; i < len(args); i++ {
		if args[i] == "-c" || args[i] == "-C" {
			i++
			continue
		}
		if !strings.HasPrefix(args[i], "-") {
			return args[i]
		}
	}
	return strings.Join(args, " ")
}

// Lines splits command output into lines, without empty ones.
func Lines(output string) []string {
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		if line = strings.TrimRight(line, "\r"); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// Fields splits NUL-separated command output (from '-z'), without empty fields.
func Fields(output string) []string {
	var fields []string
	for _, field := range strings.Split(output, "\x00") {
		if field != "" {
			fields = append(fields, field)
		}
	}
	return fields
}
