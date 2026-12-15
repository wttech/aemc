package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/wttech/aemc/pkg/cm"
	"github.com/wttech/aemc/pkg/common/cix"
	"golang.org/x/term"
)

// variableScopeFinder finds the environment or pipeline whose variables a command reads and changes.
type variableScopeFinder func(ctx context.Context) (*cm.Client, cm.VariableScope, error)

// variableInput is a variable as given in '--input-*', e.g. a YAML list of them.
type variableInput struct {
	Name    string `json:"name" yaml:"name"`
	Value   string `json:"value" yaml:"value"`
	Secret  bool   `json:"secret" yaml:"secret"`
	Service string `json:"service" yaml:"service"`
}

func (v variableInput) variable() cm.Variable {
	return cm.Variable{Name: v.Name, Value: v.Value, Type: lo.Ternary(v.Secret, cm.VariableSecret, cm.VariableString), Service: v.Service}
}

func (c *CLI) cmEnvironmentVariableCmd() *cobra.Command {
	return c.cmVariableCmd("environment", "Service the variable applies to: author, publish or preview (default: all)",
		func(ctx context.Context) (*cm.Client, cm.VariableScope, error) {
			return c.aem.CloudManager().EnvironmentVariables(ctx, "", "")
		})
}

func (c *CLI) cmPipelineVariableCmd() *cobra.Command {
	return c.cmVariableCmd("pipeline", "Step the variable applies to, as Cloud Manager names it, e.g. build or uiTest (default: build)",
		func(ctx context.Context) (*cm.Client, cm.VariableScope, error) {
			return c.aem.CloudManager().PipelineVariables(ctx, "", "")
		})
}

func (c *CLI) cmVariableCmd(kind, serviceUsage string, find variableScopeFinder) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "variable",
		Aliases: []string{"var"},
		Short:   fmt.Sprintf("Manage the variables of the %s", kind),
	}
	cmd.AddCommand(&cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   fmt.Sprintf("List the variables of the %s; secret values are never shown", kind),
		Run: func(cmd *cobra.Command, args []string) {
			client, scope, err := find(context.Background())
			if err != nil {
				c.Error(err)
				return
			}
			variables, err := client.Variables(context.Background(), scope.Links)
			if err != nil {
				c.Error(err)
				return
			}
			c.SetOutput("variables", variables)
			c.Ok(fmt.Sprintf("variable(s) of %s listed (%d)", scope, len(variables)))
		},
	})
	cmd.AddCommand(c.cmVariableSaveCmd(kind, serviceUsage, find))
	cmd.AddCommand(c.cmVariableDeleteCmd(kind, serviceUsage, find))
	return cmd
}

func (c *CLI) cmVariableSaveCmd(kind, serviceUsage string, find variableScopeFinder) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "save",
		Short: fmt.Sprintf("Set variables of the %s, sending only what differs", kind),
		Long: "Set one variable named with '--name', or many given in '--input-*' as a list of name, value, secret and service.\n" +
			"Only new or changed values are sent, in one request, as each request applies them anew; nothing differing, nothing is sent.\n" +
			"A secret value is never given as a flag: it is typed without echo in a terminal, or read from standard input or '--input-*'.\n" +
			"An existing secret is kept, as Cloud Manager never returns its value to compare; '--force' overwrites it.\n" +
			"Cloud Manager changes no type, so a variable turning secret or plain is refused until it is deleted.\n" +
			"Changing the variables of an environment updates it, so it must be ready; '--await' waits until every change is applied.",
		Run: func(cmd *cobra.Command, args []string) {
			desired, err := c.variablesToSave(cmd)
			if err != nil {
				c.Error(err)
				return
			}
			force, _ := cmd.Flags().GetBool("force")
			c.applyVariables(cmd, find, "saved", func(scope cm.VariableScope, current []cm.Variable) (cm.VariablePlan, error) {
				return scope.PlanSave(current, desired, force)
			})
		},
	}
	cmd.Flags().String("name", "", "Name of the variable; omit to read a list of variables from '--input-*'")
	cmd.Flags().String("value", "", "Value of a plain variable; omit to read it from standard input")
	cmd.Flags().Bool("secret", false, "Make it a secret, whose value Cloud Manager never returns")
	cmd.Flags().String("service", "", serviceUsage)
	cmd.Flags().Bool("force", false, "Overwrite existing secrets, whose values cannot be compared")
	addVariableAwaitFlags(cmd)
	return cmd
}

func (c *CLI) cmVariableDeleteCmd(kind, serviceUsage string, find variableScopeFinder) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "delete",
		Short: fmt.Sprintf("Delete variables of the %s", kind),
		Long: "Delete one variable named with '--name', or many given in '--input-*' as a list of name and service; an absent one is skipped.\n" +
			"A deleted secret cannot be restored, so deleting is confirmed in a terminal, or with '--yes' elsewhere.",
		Run: func(cmd *cobra.Command, args []string) {
			named, err := c.variablesNamed(cmd)
			if err != nil {
				c.Error(err)
				return
			}
			c.applyVariables(cmd, find, "deleted", func(scope cm.VariableScope, current []cm.Variable) (cm.VariablePlan, error) {
				plan := scope.PlanDelete(current, named)
				if len(plan.Changes) == 0 {
					return plan, nil
				}
				labels := lo.Map(plan.Changes, func(v cm.Variable, _ int) string { return v.Label() })
				return plan, c.confirm(cmd, fmt.Sprintf("Deleting variable(s) %s", strings.Join(labels, ", ")))
			})
		},
	}
	cmd.Flags().String("name", "", "Name of the variable; omit to read a list of variables from '--input-*'")
	cmd.Flags().String("service", "", serviceUsage)
	addYesFlag(cmd)
	addVariableAwaitFlags(cmd)
	return cmd
}

func addVariableAwaitFlags(cmd *cobra.Command) {
	cmd.Flags().Bool("await", false, "Wait until every change is applied")
	cmd.Flags().Duration("timeout", 0, "How long to wait (default 'cm.environment.timeout')")
}

// applyVariables reads the current variables, plans the changes and sends them; the output names no secret value.
func (c *CLI) applyVariables(cmd *cobra.Command, find variableScopeFinder, done string, plan func(cm.VariableScope, []cm.Variable) (cm.VariablePlan, error)) {
	ctx, stop := interruptible()
	defer stop()
	client, scope, err := find(ctx)
	if err != nil {
		c.Error(err)
		return
	}
	current, err := client.Variables(ctx, scope.Links)
	if err != nil {
		c.Error(err)
		return
	}
	changes, err := plan(scope, current)
	if err != nil {
		c.Error(err)
		return
	}
	if len(changes.Kept) > 0 {
		labels := lo.Map(changes.Kept, func(v cm.Variable, _ int) string { return v.Label() })
		log.Infof("%s > secret variable(s) kept, as their values cannot be compared: %s; overwrite them with '--force'", scope, strings.Join(labels, ", "))
	}
	await, _ := cmd.Flags().GetBool("await")
	variables, err := c.aem.CloudManager().ApplyVariables(ctx, client, scope, changes, await, c.durationFlag(cmd, "timeout", "cm.environment.timeout"))
	if variables != nil {
		c.SetOutput("variables", variables)
	}
	if err != nil {
		c.Error(err)
		return
	}
	message := fmt.Sprintf("variable(s) of %s %s (%d)", scope, done, len(changes.Changes))
	if len(changes.Changes) == 0 {
		message = fmt.Sprintf("variable(s) of %s already as wanted", scope)
	}
	if len(changes.Kept) > 0 {
		message += fmt.Sprintf("; secret(s) kept (%d)", len(changes.Kept))
	}
	c.Success(message, len(changes.Changes) > 0)
}

// variablesToSave are the variable named by flags, or the list given in '--input-*'.
func (c *CLI) variablesToSave(cmd *cobra.Command) ([]cm.Variable, error) {
	name, _ := cmd.Flags().GetString("name")
	if name == "" {
		return c.inputVariables()
	}
	secret, _ := cmd.Flags().GetBool("secret")
	service, _ := cmd.Flags().GetString("service")
	value, _ := cmd.Flags().GetString("value")
	if cmd.Flags().Changed("value") {
		if secret {
			return nil, fmt.Errorf("a secret value is not taken from '--value', as flags stay in shell history and process lists; type it when asked, or pipe it in")
		}
	} else {
		var err error
		if value, err = readSecret(fmt.Sprintf("value of variable '%s'", name)); err != nil {
			return nil, err
		}
	}
	return []cm.Variable{variableInput{Name: name, Value: value, Secret: secret, Service: service}.variable()}, nil
}

// variablesNamed are the variable named by flags, or the list given in '--input-*'.
func (c *CLI) variablesNamed(cmd *cobra.Command) ([]cm.Variable, error) {
	name, _ := cmd.Flags().GetString("name")
	if name == "" {
		return c.inputVariables()
	}
	service, _ := cmd.Flags().GetString("service")
	return []cm.Variable{{Name: name, Service: service}}, nil
}

func (c *CLI) inputVariables() ([]cm.Variable, error) {
	var inputs []variableInput
	if err := c.ReadInput(&inputs); err != nil {
		return nil, fmt.Errorf("name a variable with '--name', or give a list of them in '--input-*': %w", err)
	}
	if len(inputs) == 0 {
		return nil, fmt.Errorf("name a variable with '--name', or give a list of them in '--input-*'")
	}
	return lo.Map(inputs, func(v variableInput, _ int) cm.Variable { return v.variable() }), nil
}

// readSecret reads a secret without echo in a terminal, or from standard input otherwise, without its last line break.
func readSecret(what string) (string, error) {
	if cix.Terminal(os.Stdin) {
		fmt.Fprintf(os.Stderr, "%s: ", strings.ToUpper(what[:1])+what[1:])
		value, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", fmt.Errorf("cannot read the %s: %w", what, err)
		}
		return string(value), nil
	}
	value, err := io.ReadAll(os.Stdin)
	if err != nil {
		return "", fmt.Errorf("cannot read the %s from standard input: %w", what, err)
	}
	return strings.TrimSuffix(strings.TrimSuffix(string(value), "\n"), "\r"), nil
}
