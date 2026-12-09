package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/wttech/aemc/pkg"
	"github.com/wttech/aemc/pkg/cloudmanager"
)

func (c *CLI) cloudManagerCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "cloudmanager",
		Aliases: []string{"cm"},
		Short:   "Communicate with Adobe Cloud Manager",
		Long: "Communicate with Adobe Cloud Manager: read programs and environments, run pipelines and await their executions.\n" +
			"Exit codes: 0 ok, 1 error, 2 failed, 3 cancelled, 4 timeout, 5 busy; the same is in the output field 'status'.",
	}
	cv := c.config.Values()
	for _, name := range []string{"program", "environment", "pipeline"} {
		cmd.PersistentFlags().String(name, cv.GetString("cloudmanager."+name), fmt.Sprintf("Name or ID of the %s", name))
		_ = cv.BindPFlag("cloudmanager."+name, cmd.PersistentFlags().Lookup(name))
	}
	cmd.AddCommand(c.cmProgramCmd())
	cmd.AddCommand(c.cmEnvironmentCmd())
	cmd.AddCommand(c.cmPipelineCmd())
	cmd.AddCommand(c.cmExecutionCmd())
	return cmd
}

func (c *CLI) cmProgramCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "program",
		Aliases: []string{"prog"},
		Short:   "Read Cloud Manager programs",
	}
	cmd.AddCommand(&cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List the programs the credentials reach",
		Run: func(cmd *cobra.Command, args []string) {
			programs, err := c.aem.CloudManager().Programs(context.Background())
			if err != nil {
				c.Error(err)
				return
			}
			c.SetOutput("programs", programs)
			c.Ok(fmt.Sprintf("program(s) listed (%d)", len(programs)))
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "read",
		Short: "Read the program",
		Run: func(cmd *cobra.Command, args []string) {
			_, program, err := c.aem.CloudManager().FindProgram(context.Background(), "")
			if err != nil {
				c.Error(err)
				return
			}
			c.SetOutput("program", program)
			c.Ok(fmt.Sprintf("program '%s' read", program.Name))
		},
	})
	return cmd
}

func (c *CLI) cmEnvironmentCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "environment",
		Aliases: []string{"env"},
		Short:   "Read Cloud Manager environments",
	}
	cmd.AddCommand(&cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List the environments of the program",
		Run: func(cmd *cobra.Command, args []string) {
			client, program, err := c.aem.CloudManager().FindProgram(context.Background(), "")
			if err != nil {
				c.Error(err)
				return
			}
			environments, err := client.Environments(context.Background(), *program)
			if err != nil {
				c.Error(err)
				return
			}
			c.SetOutput("environments", environments)
			c.Ok(fmt.Sprintf("environment(s) of program '%s' listed (%d)", program.Name, len(environments)))
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "read",
		Short: "Read the environment",
		Run: func(cmd *cobra.Command, args []string) {
			_, environment, err := c.aem.CloudManager().FindEnvironment(context.Background(), "", "")
			if err != nil {
				c.Error(err)
				return
			}
			c.SetOutput("environment", environment)
			c.Ok(fmt.Sprintf("environment '%s' read", environment.Name))
		},
	})
	awaitCmd := &cobra.Command{
		Use:   "await",
		Short: "Wait until the environment is ready",
		Long:  "Wait until the environment has a status of 'cloudmanager.environment_status.ready'.",
		Run: func(cmd *cobra.Command, args []string) {
			ctx, stop := interruptible()
			defer stop()
			timeout := c.durationFlag(cmd, "timeout", "cloudmanager.environment_status.timeout")
			environment, err := c.aem.CloudManager().AwaitEnvironment(ctx, "", "", timeout)
			if environment != nil {
				c.SetOutput("environment", environment)
			}
			if err != nil {
				c.Error(err)
				return
			}
			c.Ok(fmt.Sprintf("environment '%s' is %s", environment.Name, environment.Status))
		},
	}
	awaitCmd.Flags().Duration("timeout", 0, "How long to wait (default 'cloudmanager.environment_status.timeout')")
	cmd.AddCommand(awaitCmd)
	return cmd
}

func (c *CLI) cmPipelineCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "pipeline",
		Aliases: []string{"pipe"},
		Short:   "Read and run Cloud Manager pipelines",
	}
	cmd.AddCommand(&cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List the pipelines of the program",
		Run: func(cmd *cobra.Command, args []string) {
			client, program, err := c.aem.CloudManager().FindProgram(context.Background(), "")
			if err != nil {
				c.Error(err)
				return
			}
			pipelines, err := client.Pipelines(context.Background(), *program)
			if err != nil {
				c.Error(err)
				return
			}
			c.SetOutput("pipelines", pipelines)
			c.Ok(fmt.Sprintf("pipeline(s) of program '%s' listed (%d)", program.Name, len(pipelines)))
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "read",
		Short: "Read the pipeline",
		Run: func(cmd *cobra.Command, args []string) {
			_, _, pipeline, err := c.aem.CloudManager().FindPipeline(context.Background(), "", "")
			if err != nil {
				c.Error(err)
				return
			}
			c.SetOutput("pipeline", pipeline)
			c.Ok(fmt.Sprintf("pipeline '%s' read", pipeline.Name))
		},
	})
	cmd.AddCommand(c.cmPipelineRunCmd())
	cmd.AddCommand(&cobra.Command{
		Use:   "cache-delete",
		Short: "Delete the build cache of the pipeline",
		Run: func(cmd *cobra.Command, args []string) {
			client, _, pipeline, err := c.aem.CloudManager().FindPipeline(context.Background(), "", "")
			if err != nil {
				c.Error(err)
				return
			}
			if err := client.DeleteCache(context.Background(), *pipeline); err != nil {
				c.Error(err)
				return
			}
			c.Changed(fmt.Sprintf("build cache of pipeline '%s' deleted", pipeline.Name))
		},
	})
	return cmd
}

func (c *CLI) cmPipelineRunCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "run",
		Args:  cobra.NoArgs, // '--ref-restore main' would otherwise drop 'main' silently; it is '--ref-restore=main'
		Short: "Start the pipeline, optionally awaiting its execution",
		Long: "Start the pipeline, optionally awaiting its execution.\n" +
			"With '--ref' the build phases are pointed at that branch or tag first; the previous ref is in the output field 'previousRef'.\n" +
			"For CI jobs that may be repeated, '--if-busy attach-own' follows the execution an earlier attempt of the same credentials started.",
		Run: func(cmd *cobra.Command, args []string) {
			ref, _ := cmd.Flags().GetString("ref")
			refRestore, _ := cmd.Flags().GetString("ref-restore")
			await, _ := cmd.Flags().GetBool("await")
			ifBusy, _ := cmd.Flags().GetString("if-busy")
			if !lo.Contains(pkg.IfBusyValues(), ifBusy) {
				c.Error(fmt.Errorf("flag 'if-busy' must be one of: %s", strings.Join(pkg.IfBusyValues(), ", ")))
				return
			}
			if refRestore != "" && (ref == "" || !await) {
				c.Error(fmt.Errorf("flag 'ref-restore' needs '--ref' and '--await', as the ref is restored once the build has taken the code"))
				return
			}
			until, ok := c.executionUntil(cmd)
			if !ok {
				return
			}
			ctx, stop := interruptible()
			defer stop()
			cm := c.aem.CloudManager()
			client, program, pipeline, err := cm.FindPipeline(ctx, "", "")
			if err != nil {
				c.Error(err)
				return
			}
			run, err := cm.RunPipeline(ctx, client, *pipeline, pkg.RunOptions{Ref: ref, IfBusy: ifBusy, RefRestore: refRestore})
			if run.PreviousRef != "" {
				c.SetOutput("previousRef", run.PreviousRef)
			}
			if err != nil {
				if refRestore != "" {
					c.SetOutput("refRestored", run.RefRestored)
				}
				c.Error(err)
				return
			}
			execution := run.Execution
			c.executionURL(*program, *execution)
			if await {
				opts := pkg.AwaitOptions{Until: until, Timeout: c.durationFlag(cmd, "timeout", "cloudmanager.execution.timeout")}
				var guard *pkg.RefGuard
				if ref != "" {
					guard = cm.NewRefGuard(ctx, client, *pipeline, ref, run.RestoreRef)
					opts.Watch = guard.Watch
				}
				execution, err = cm.AwaitExecution(ctx, client, *pipeline, *execution, opts)
				if guard != nil {
					guard.Finish(execution)
					if refRestore != "" {
						c.SetOutput("refRestored", guard.Restored())
					}
				}
				if c.executionOutput(execution, err) {
					return
				}
			} else {
				c.executionOutput(execution, nil)
			}
			c.Success(fmt.Sprintf("pipeline '%s' execution '%s' is %s", pipeline.Name, execution.ID, execution.Status), run.Started)
		},
	}
	cmd.Flags().String("ref", "", "Branch or tag to build")
	cmd.Flags().String("ref-restore", "", "Point the pipeline back at a ref once the build has taken the code (needs '--ref' and '--await'); alone, at the ref this run changed, with '=<ref>' at that ref, also when a retried job did not change it")
	cmd.Flags().Lookup("ref-restore").NoOptDefVal = pkg.RefRestorePrevious
	cmd.Flags().Bool("await", false, "Wait for the execution (see '--until')")
	cmd.Flags().String("if-busy", pkg.IfBusyFail, fmt.Sprintf("What to do when the pipeline already runs: %s", strings.Join(pkg.IfBusyValues(), ", ")))
	c.executionAwaitFlags(cmd)
	return cmd
}

func (c *CLI) cmExecutionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "execution",
		Aliases: []string{"exec"},
		Short:   "Read and await Cloud Manager pipeline executions",
	}
	cmd.AddCommand(&cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List the latest executions of the pipeline",
		Run: func(cmd *cobra.Command, args []string) {
			client, _, pipeline, err := c.aem.CloudManager().FindPipeline(context.Background(), "", "")
			if err != nil {
				c.Error(err)
				return
			}
			executions, err := client.Executions(context.Background(), *pipeline)
			if err != nil {
				c.Error(err)
				return
			}
			c.SetOutput("executions", executions)
			c.Ok(fmt.Sprintf("execution(s) of pipeline '%s' listed (%d)", pipeline.Name, len(executions)))
		},
	})
	readCmd := &cobra.Command{
		Use:   "read",
		Short: "Read an execution of the pipeline",
		Run: func(cmd *cobra.Command, args []string) {
			_, program, pipeline, execution, ok := c.selectedExecution(context.Background(), cmd, 0)
			if !ok {
				return
			}
			if execution == nil {
				c.Ok(fmt.Sprintf("pipeline '%s' runs no execution", pipeline.Name))
				return
			}
			c.executionURL(*program, *execution)
			c.executionOutput(execution, nil)
			c.Ok(fmt.Sprintf("pipeline '%s' execution '%s' is %s", pipeline.Name, execution.ID, execution.Status))
		},
	}
	c.executionSelectFlags(readCmd)
	cmd.AddCommand(readCmd)
	awaitCmd := &cobra.Command{
		Use:   "await",
		Short: "Wait for an execution of the pipeline",
		Long: "Wait for an execution of the pipeline, named by '--execution' or the running one with '--current'.\n" +
			"With '--wait-start', '--current' first waits for an execution to start, e.g. one a git push triggers.",
		Run: func(cmd *cobra.Command, args []string) {
			until, ok := c.executionUntil(cmd)
			if !ok {
				return
			}
			ctx, stop := interruptible()
			defer stop()
			waitStart, _ := cmd.Flags().GetDuration("wait-start")
			client, program, pipeline, execution, ok := c.selectedExecution(ctx, cmd, waitStart)
			if !ok {
				return
			}
			if execution == nil {
				c.Error(fmt.Errorf("pipeline '%s' runs no execution to await; '--wait-start' waits for one to start", pipeline.Name))
				return
			}
			c.executionURL(*program, *execution)
			opts := pkg.AwaitOptions{Until: until, Timeout: c.durationFlag(cmd, "timeout", "cloudmanager.execution.timeout")}
			execution, err := c.aem.CloudManager().AwaitExecution(ctx, client, *pipeline, *execution, opts)
			if c.executionOutput(execution, err) {
				return
			}
			c.Ok(fmt.Sprintf("pipeline '%s' execution '%s' reached '%s'", pipeline.Name, execution.ID, until))
		},
	}
	c.executionSelectFlags(awaitCmd)
	c.executionAwaitFlags(awaitCmd)
	awaitCmd.Flags().Duration("wait-start", 0, "With '--current', how long to wait for an execution to start when the pipeline is idle")
	cmd.AddCommand(awaitCmd)
	return cmd
}

func (c *CLI) executionSelectFlags(cmd *cobra.Command) {
	cmd.Flags().String("execution", "", "ID of the execution")
	cmd.Flags().Bool("current", false, "Use the execution the pipeline runs now")
	cmd.MarkFlagsMutuallyExclusive("execution", "current")
	cmd.MarkFlagsOneRequired("execution", "current")
}

func (c *CLI) executionAwaitFlags(cmd *cobra.Command) {
	cmd.Flags().String("until", pkg.UntilFinished, "What to wait for: finished, waiting, step=<action>[:<environmentType>], step-finished=<action>[:<environmentType>], deploy-command=<type>:<instance>")
	cmd.Flags().Duration("timeout", 0, "How long to wait (default 'cloudmanager.execution.timeout')")
}

// selectedExecution reads the execution named by '--execution', or the current one with '--current' (nil when the pipeline is idle,
// unless waitStart is given and an execution starts within it).
func (c *CLI) selectedExecution(ctx context.Context, cmd *cobra.Command, waitStart time.Duration) (*cloudmanager.Client, *cloudmanager.Program, *cloudmanager.Pipeline, *cloudmanager.Execution, bool) {
	cm := c.aem.CloudManager()
	client, program, pipeline, err := cm.FindPipeline(ctx, "", "")
	if err != nil {
		c.Error(err)
		return nil, nil, nil, nil, false
	}
	var execution *cloudmanager.Execution
	if id, _ := cmd.Flags().GetString("execution"); id != "" {
		execution, err = client.Execution(ctx, *pipeline, id)
	} else if execution, err = client.CurrentExecution(ctx, *pipeline); err == nil && execution == nil && waitStart > 0 {
		execution, err = cm.AwaitStart(ctx, client, *pipeline, waitStart)
	}
	if err != nil {
		c.Error(err)
		return nil, nil, nil, nil, false
	}
	return client, program, pipeline, execution, true
}

func (c *CLI) executionUntil(cmd *cobra.Command) (pkg.ExecutionUntil, bool) {
	value, _ := cmd.Flags().GetString("until")
	until, err := pkg.ParseExecutionUntil(value)
	if err != nil {
		c.Error(err)
		return until, false
	}
	return until, true
}

// executionURL logs and outputs where the execution is seen in Cloud Manager, so a person can follow it there.
func (c *CLI) executionURL(program cloudmanager.Program, execution cloudmanager.Execution) {
	if url := c.aem.CloudManager().ExecutionURL(program, execution); url != "" {
		c.SetOutput("url", url)
		log.Infof("execution '%s' > see %s", execution.ID, url)
	}
}

// executionOutput sets the execution and its steps, also when awaiting it failed; it tells whether there was an error.
func (c *CLI) executionOutput(execution *cloudmanager.Execution, err error) bool {
	if execution != nil {
		c.SetOutput("execution", execution)
		c.SetOutput("steps", execution.Steps())
	}
	if err != nil {
		c.Error(err)
		return true
	}
	return false
}

// durationFlag reads a duration flag, or the config value when the flag is not given.
func (c *CLI) durationFlag(cmd *cobra.Command, name, key string) time.Duration {
	if cmd.Flags().Changed(name) {
		value, _ := cmd.Flags().GetDuration(name)
		return value
	}
	return c.config.Values().GetDuration(key)
}

// interruptible is a context done on Ctrl+C or when a CI job is cancelled (SIGTERM), so a wait ends with a hint instead of being killed.
func interruptible() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}
