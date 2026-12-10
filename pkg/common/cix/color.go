package cix

import (
	"os"

	"github.com/mattn/go-isatty"
)

// ColorDisabled tells whether to write output without ANSI colors. NO_COLOR wins (https://no-color.org), then
// FORCE_COLOR (https://force-color.org), then a detected CI service, all of which render colors in their logs,
// then a dumb terminal, and last whether the output is a terminal at all.
func ColorDisabled(env Getenv, terminal bool) bool {
	switch {
	case env("NO_COLOR") != "":
		return true
	case env("FORCE_COLOR") != "":
		return false
	case Detect(env) != None:
		return false
	case env("TERM") == "dumb":
		return true
	default:
		return !terminal
	}
}

// Terminal tells whether the file is an interactive terminal, so that it can redraw a line (e.g. a progress bar).
func Terminal(file *os.File) bool {
	fd := file.Fd()
	return isatty.IsTerminal(fd) || isatty.IsCygwinTerminal(fd)
}
