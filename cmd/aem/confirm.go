package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/wttech/aemc/pkg/common/cix"
)

var errNotConfirmed = errors.New("not confirmed; nothing changed")

// addYesFlag lets an irreversible command run without asking, as a script or a CI job must say so explicitly.
func addYesFlag(cmd *cobra.Command) {
	cmd.Flags().Bool("yes", false, "Confirm the irreversible change without asking; needed when not running in a terminal")
}

// confirm guards an irreversible change: it asks y/N in a terminal and, elsewhere, needs '--yes'
// (as the GitHub CLI, Terraform's '-auto-approve' and the Azure CLI do), so a scripting mistake cannot destroy data.
func (c *CLI) confirm(cmd *cobra.Command, change string) error {
	if yes, _ := cmd.Flags().GetBool("yes"); yes {
		return nil
	}
	if !cix.Terminal(os.Stdin) || !cix.Terminal(os.Stderr) {
		return fmt.Errorf("%s cannot be undone; confirm it with '--yes' when not running in a terminal", change)
	}
	fmt.Fprintf(os.Stderr, "%s cannot be undone. Continue? [y/N] ", change)
	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return nil
	default:
		return errNotConfirmed
	}
}
