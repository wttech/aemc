package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/wttech/aemc/pkg/cm"
	"github.com/wttech/aemc/pkg/common/cix"
	"github.com/wttech/aemc/pkg/common/fmtx"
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
		cmd.PersistentFlags().String(name, cv.GetString("cm."+name+".default"), fmt.Sprintf("Name or ID of the %s", name))
		_ = cv.BindPFlag("cm."+name+".default", cmd.PersistentFlags().Lookup(name))
	}
	cmd.AddCommand(c.cmProgramCmd())
	cmd.AddCommand(c.cmEnvironmentCmd())
	cmd.AddCommand(c.cmPipelineCmd())
	cmd.AddCommand(c.cmExecutionCmd())
	cmd.AddCommand(c.cmRepositoryCmd())
	cmd.AddCommand(c.cmCDNCmd())
	cmd.AddCommand(c.cmRDECmd())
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
			c.Ok(fmt.Sprintf("program %s read", fmtx.Quote(program.Name)))
		},
	})
	return cmd
}

func (c *CLI) cmEnvironmentCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "environment",
		Aliases: []string{"env"},
		Short:   "Read Cloud Manager environments, manage their variables and read their logs",
	}
	cmd.AddCommand(c.cmEnvironmentVariableCmd())
	cmd.AddCommand(c.cmEnvironmentLogCmd())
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
			c.Ok(fmt.Sprintf("environment(s) of program %s listed (%d)", fmtx.Quote(program.Name), len(environments)))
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
			c.Ok(fmt.Sprintf("environment %s read", fmtx.Quote(environment.Name)))
		},
	})
	awaitCmd := &cobra.Command{
		Use:   "await",
		Short: "Wait until the environment is ready",
		Long:  "Wait until the environment has a status of 'cm.environment.status.ready'.",
		Run: func(cmd *cobra.Command, args []string) {
			ctx, stop := interruptible()
			defer stop()
			timeout := c.durationFlag(cmd, "timeout", "cm.environment.timeout")
			environment, err := c.aem.CloudManager().AwaitEnvironment(ctx, "", "", timeout)
			if environment != nil {
				c.SetOutput("environment", environment)
			}
			if err != nil {
				c.Error(err)
				return
			}
			c.Ok(fmt.Sprintf("environment %s is %s", fmtx.Quote(environment.Name), environment.Status))
		},
	}
	awaitCmd.Flags().Duration("timeout", 0, "How long to wait (default 'cm.environment.timeout')")
	cmd.AddCommand(awaitCmd)
	return cmd
}

func (c *CLI) cmPipelineCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "pipeline",
		Aliases: []string{"pipe"},
		Short:   "Read and run Cloud Manager pipelines and manage their variables",
	}
	cmd.AddCommand(c.cmPipelineVariableCmd())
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
			c.Ok(fmt.Sprintf("pipeline(s) of program %s listed (%d)", fmtx.Quote(program.Name), len(pipelines)))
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
			c.Ok(fmt.Sprintf("pipeline %s read", fmtx.Quote(pipeline.Name)))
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
			c.SetOutput("pipeline", pipeline)
			c.Changed(fmt.Sprintf("build cache of pipeline %s deleted", fmtx.Quote(pipeline.Name)))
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
			"With '--publish' a directory is published to the Cloud Manager git first and exactly that commit is built, also when the push itself started the pipeline; " +
			"a busy pipeline gets nothing pushed, unless '--if-busy wait' or 'cancel' frees it first.\n" +
			"For CI jobs that may be repeated, '--if-busy attach-own' follows the execution an earlier attempt of the same credentials started.\n" +
			"'--mode emergency' skips the security and performance tests of a production pipeline, where Adobe has enabled it for the program; a running execution in another mode is not followed.",
		Run: func(cmd *cobra.Command, args []string) {
			ref, _ := cmd.Flags().GetString("ref")
			refRestore, _ := cmd.Flags().GetString("ref-restore")
			await, _ := cmd.Flags().GetBool("await")
			ifBusy, _ := cmd.Flags().GetString("if-busy")
			if !lo.Contains(cm.IfBusyValues(), ifBusy) {
				c.Error(fmt.Errorf("flag 'if-busy' must be one of: %s", strings.Join(cm.IfBusyValues(), ", ")))
				return
			}
			mode := ""
			if cmd.Flags().Changed("mode") {
				value, _ := cmd.Flags().GetString("mode")
				parsed, err := cm.ParseMode(value)
				if err != nil {
					c.Error(fmt.Errorf("flag 'mode' %w", err))
					return
				}
				mode = parsed
			}
			if cmd.Flags().Changed("auto-advance") && !await {
				c.Error(fmt.Errorf("flag 'auto-advance' needs '--await', as steps are advanced while the execution is awaited"))
				return
			}
			if cmd.Flags().Changed("publish") && cmd.Flags().Changed("commit") {
				c.Error(fmt.Errorf("flag 'publish' builds the commit it pushes, so it does not go with '--commit'"))
				return
			}
			if refRestore != "" && (ref == "" || !await) {
				c.Error(fmt.Errorf("flag 'ref-restore' needs '--ref' and '--await', as the ref is restored once the execution is over"))
				return
			}
			until, ok := c.executionUntil(cmd)
			if !ok {
				return
			}
			if refRestore != "" && until.Mode != cm.UntilFinished {
				c.Error(fmt.Errorf("flag 'ref-restore' needs '--until finished', as Cloud Manager refuses pipeline changes while the execution runs"))
				return
			}
			ctx, stop := interruptible()
			defer stop()
			manager := c.aem.CloudManager()
			client, program, pipeline, err := manager.FindPipeline(ctx, "", "")
			if err != nil {
				c.Error(err)
				return
			}
			advance, ok := c.autoAdvance(ctx, cmd, client, *pipeline, until)
			if !ok {
				return
			}
			commit, _ := cmd.Flags().GetString("commit")
			opts := cm.RunOptions{Ref: ref, Commit: commit, IfBusy: ifBusy, RefRestore: refRestore, BusyTimeout: c.durationFlag(cmd, "timeout", "cm.execution.timeout"), Mode: mode}
			publication, ok := c.cmRunPublish(ctx, cmd, client, pipeline, opts)
			if !ok {
				return
			}
			if publication != nil {
				commit = publication.Commit
				opts.Commit = commit
			}
			run, err := manager.RunPipeline(ctx, client, *pipeline, opts)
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
				opts := cm.AwaitOptions{Until: until, Timeout: c.durationFlag(cmd, "timeout", "cm.execution.timeout")}
				var guard *cm.RefGuard
				var guardWatch func(cm.Execution) error
				if ref != "" {
					guard = manager.NewRefGuard(ctx, client, *pipeline, ref, run.RestoreRef)
					guardWatch = guard.Watch
				}
				var commitWatch func(cm.Execution) error
				if commit != "" {
					commitWatch = cm.NewCommitGuard(commit).Watch
				}
				opts.Watch = cm.Watches(guardWatch, commitWatch, advance.Watch)
				execution, err = manager.AwaitExecution(ctx, client, *pipeline, *execution, opts)
				if guard != nil {
					guard.Finish(execution)
					if refRestore != "" {
						c.SetOutput("refRestored", guard.Restored())
					}
					if err == nil {
						err = guard.Err()
					}
				}
				c.failedStepLog(ctx, client, err)
				if c.executionOutput(execution, err) {
					return
				}
			} else {
				c.executionOutput(execution, nil)
			}
			message := fmt.Sprintf("pipeline %s execution '%s' is %s", fmtx.Quote(pipeline.Name), execution.ID, execution.Status)
			if await && until.Mode != cm.UntilFinished {
				message = fmt.Sprintf("pipeline %s execution '%s' reached '%s'", fmtx.Quote(pipeline.Name), execution.ID, until)
			}
			c.Success(message, run.Started || advance.Advanced() || (publication != nil && publication.Changed))
		},
	}
	cmd.Flags().String("ref", "", "Branch or tag to build")
	cmd.Flags().String("commit", "", "Git commit the execution must build, e.g. the output field 'commit' of 'repository publish'; an execution building it is followed whatever '--if-busy' says, and it is checked while awaiting")
	cmd.Flags().String("publish", "", "Publish a directory to the branch the pipeline builds first, as 'repository publish' does, and build that commit (see '--commit'); alone, the current directory")
	cmd.Flags().Lookup("publish").NoOptDefVal = "."
	cmd.Flags().String("ref-restore", "", "Point the pipeline back at a ref once the execution is over (needs '--ref' and '--await' until finished); alone, at the ref this run changed, with '=<ref>' at that ref, also when a retried job did not change it")
	cmd.Flags().Lookup("ref-restore").NoOptDefVal = cm.RefRestorePrevious
	cmd.Flags().Bool("await", false, "Wait for the execution (see '--until')")
	cmd.Flags().String("mode", "", fmt.Sprintf("Pipeline execution mode: %s (default: Cloud Manager's own); 'emergency' needs Adobe to enable it for the program", strings.Join(cm.ModeValues(), ", ")))
	cmd.Flags().String("if-busy", cm.IfBusyFail, fmt.Sprintf("What to do when the pipeline already runs: %s ('wait' starts once it has ended, within '--timeout'; 'cancel' stops it, whoever started it)", strings.Join(cm.IfBusyValues(), ", ")))
	c.executionAwaitFlags(cmd)
	return cmd
}

func (c *CLI) cmRepositoryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "repository",
		Aliases: []string{"repo"},
		Short:   "Read Cloud Manager git repositories and publish code to them",
	}
	cmd.PersistentFlags().String("repository", "", "Name or ID of the repository (default: the one the pipeline builds)")
	cmd.AddCommand(&cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List the git repositories of the program",
		Run: func(cmd *cobra.Command, args []string) {
			program, repositories, err := c.aem.CloudManager().Repositories(context.Background())
			if err != nil {
				c.Error(err)
				return
			}
			c.SetOutput("repositories", repositories)
			c.Ok(fmt.Sprintf("repository(ies) of program %s listed (%d)", fmtx.Quote(program.Name), len(repositories)))
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "read",
		Short: "Read the repository, and the branch the pipeline builds when no repository is named",
		Run: func(cmd *cobra.Command, args []string) {
			repositoryRef, _ := cmd.Flags().GetString("repository")
			repository, branch, err := c.aem.CloudManager().FindRepository(context.Background(), repositoryRef)
			if err != nil {
				c.Error(err)
				return
			}
			c.SetOutput("repository", repository)
			if branch != "" {
				c.SetOutput("branch", branch)
			}
			c.Ok(fmt.Sprintf("repository %s read", fmtx.Quote(repository.Name)))
		},
	})
	cmd.AddCommand(c.cmRepositoryPublishCmd())
	return cmd
}

func (c *CLI) cmRepositoryPublishCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "publish",
		Args:  cobra.NoArgs,
		Short: "Push a snapshot of a directory to the repository, as one commit naming its source",
		Long: "Push a snapshot of a directory to a branch of a git repository Cloud Manager hosts, by default the repository and branch the pipeline builds.\n" +
			"The snapshot is the directory as it is on disk, without what git ignores and without '.git'; nested git checkouts are included as plain files.\n" +
			"Each snapshot is a commit on top of the branch, so nothing is overwritten; '--single-commit' replaces the branch with the snapshot alone.\n" +
			"A snapshot the branch already holds is not pushed again. The pushed commit is in the output field 'commit', for 'pipeline run --commit'.\n" +
			"Credentials: 'cm.git.username' and 'cm.git.password', or git's own credential helpers when they are empty.",
		Run: func(cmd *cobra.Command, args []string) {
			repositoryRef, _ := cmd.Flags().GetString("repository")
			branch, _ := cmd.Flags().GetString("branch")
			dir, _ := cmd.Flags().GetString("dir")
			singleCommit, _ := cmd.Flags().GetBool("single-commit")
			ctx, stop := interruptible()
			defer stop()
			manager := c.aem.CloudManager()
			repository, branch, err := manager.PublishTarget(ctx, repositoryRef, branch)
			if err != nil {
				c.Error(err)
				return
			}
			publication, err := manager.Publish(ctx, *repository, branch, dir, singleCommit)
			if err != nil {
				c.Error(err)
				return
			}
			c.SetOutput("publication", publication)
			c.SetOutput("commit", publication.Commit)
			if !publication.Changed {
				c.Ok(publicationMessage(*publication))
				return
			}
			c.Changed(publicationMessage(*publication))
		},
	}
	cmd.Flags().String("branch", "", "Branch to publish to (default: the one the pipeline builds)")
	cmd.Flags().String("dir", ".", "Directory to publish")
	cmd.Flags().Bool("single-commit", false, "Replace the branch with one commit holding the snapshot alone, instead of adding a commit on top")
	return cmd
}

func (c *CLI) cmExecutionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "execution",
		Aliases: []string{"exec"},
		Short:   "Read, await, advance and cancel Cloud Manager pipeline executions",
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
			c.Ok(fmt.Sprintf("execution(s) of pipeline %s listed (%d)", fmtx.Quote(pipeline.Name), len(executions)))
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
				c.Ok(fmt.Sprintf("pipeline %s runs no execution", fmtx.Quote(pipeline.Name)))
				return
			}
			c.executionURL(*program, *execution)
			c.executionOutput(execution, nil)
			c.Ok(fmt.Sprintf("pipeline %s execution '%s' is %s", fmtx.Quote(pipeline.Name), execution.ID, execution.Status))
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
				c.Error(fmt.Errorf("pipeline %s runs no execution to await; '--wait-start' waits for one to start", fmtx.Quote(pipeline.Name)))
				return
			}
			advance, ok := c.autoAdvance(ctx, cmd, client, *pipeline, until)
			if !ok {
				return
			}
			c.executionURL(*program, *execution)
			opts := cm.AwaitOptions{Until: until, Timeout: c.durationFlag(cmd, "timeout", "cm.execution.timeout"), Watch: advance.Watch}
			execution, err := c.aem.CloudManager().AwaitExecution(ctx, client, *pipeline, *execution, opts)
			c.failedStepLog(ctx, client, err)
			if c.executionOutput(execution, err) {
				return
			}
			c.Success(fmt.Sprintf("pipeline %s execution '%s' reached '%s'", fmtx.Quote(pipeline.Name), execution.ID, until), advance.Advanced())
		},
	}
	c.executionSelectFlags(awaitCmd)
	c.executionAwaitFlags(awaitCmd)
	awaitCmd.Flags().Duration("wait-start", 0, "With '--current', how long to wait for an execution to start when the pipeline is idle")
	cmd.AddCommand(awaitCmd)
	cmd.AddCommand(c.cmExecutionDecisionCmd(cm.DecisionAdvance))
	cmd.AddCommand(c.cmExecutionDecisionCmd(cm.DecisionCancel))
	cmd.AddCommand(c.cmExecutionStepCmd())
	cmd.AddCommand(c.cmExecutionSummaryCmd())
	cmd.AddCommand(c.cmExecutionReportCmd())
	return cmd
}

func (c *CLI) cmExecutionStepCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "step",
		Short: "Read the log and metrics of an execution step",
	}
	logCmd := &cobra.Command{
		Use:   "log",
		Short: "Download or follow the log of a step",
		Long: "Download the log of a step, or follow it while the step runs with '--follow'.\n" +
			"The log is written to '--file', else to the standard output, which needs the text output format.",
		Run: func(cmd *cobra.Command, args []string) {
			name, _ := cmd.Flags().GetString("name")
			follow, _ := cmd.Flags().GetBool("follow")
			file, _ := cmd.Flags().GetString("file")
			if file == "" && c.outputFormat != fmtx.Text {
				c.Error(fmt.Errorf("flag 'file' is needed with output format '%s', as the log would mix with the output", c.outputFormat))
				return
			}
			ctx, stop := interruptible()
			defer stop()
			client, program, pipeline, execution, step, ok := c.selectedStep(ctx, cmd)
			if !ok {
				return
			}
			// A log written to the console is the output itself; fields after it would mix with it
			if file != "" {
				c.stepOutput(*program, *execution, *step)
			}
			address, err := client.StepLogURL(ctx, *step, name)
			if err != nil {
				c.Error(err)
				return
			}
			out, finish, err := logTarget(file)
			if err != nil {
				c.Error(err)
				return
			}
			manager := c.aem.CloudManager()
			reader := manager.LogReader()
			if follow {
				var copied int64
				copied, err = reader.Follow(ctx, func(ctx context.Context) (string, error) { return client.StepLogURL(ctx, *step, name) }, out, func(ctx context.Context) (bool, error) {
					return manager.StepRunning(ctx, client, *pipeline, *execution, *step)
				})
				if err == nil && copied == 0 {
					log.Warnf("step '%s' > its log is empty", step.Label())
				}
			} else {
				err = reader.Download(ctx, address, out)
			}
			if err = finish(err); err != nil {
				c.Error(err)
				return
			}
			if file != "" {
				c.SetOutput("file", file)
			}
			c.Ok(fmt.Sprintf("pipeline %s execution '%s' step '%s' log read", fmtx.Quote(pipeline.Name), execution.ID, step.Label()))
		},
	}
	c.executionSelectFlags(logCmd)
	c.stepSelectFlag(logCmd)
	logCmd.Flags().String("name", "", "Another log of the step, e.g. 'sonarLogFile' of 'codeQuality'")
	logCmd.Flags().Bool("follow", false, "Follow the log while the step runs")
	logCmd.Flags().String("file", "", "File to write the log to")
	cmd.AddCommand(logCmd)

	metricsCmd := &cobra.Command{
		Use:   "metrics",
		Short: "Read the quality-gate metrics of a step",
		Run: func(cmd *cobra.Command, args []string) {
			ctx := context.Background()
			client, program, pipeline, execution, step, ok := c.selectedStep(ctx, cmd)
			if !ok {
				return
			}
			c.stepOutput(*program, *execution, *step)
			metrics, err := client.StepMetrics(ctx, *step)
			if err != nil {
				c.Error(err)
				return
			}
			c.SetOutput("metrics", metrics.Metrics)
			failed := lo.CountBy(metrics.Metrics, func(m cm.Metric) bool { return m.Failed() })
			c.Ok(fmt.Sprintf("pipeline %s execution '%s' step '%s' metrics read (%d, failed: %d)", fmtx.Quote(pipeline.Name), execution.ID, step.Label(), len(metrics.Metrics), failed))
		},
	}
	c.executionSelectFlags(metricsCmd)
	c.stepSelectFlag(metricsCmd)
	cmd.AddCommand(metricsCmd)
	return cmd
}

func (c *CLI) cmExecutionSummaryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "summary",
		Short: "Summarize an execution, as tables or as Markdown for a CI job summary",
		Long: "Summarize an execution: its steps and their quality-gate metrics.\n" +
			"It is shown as tables; with '--file' it is appended there as Markdown, e.g. '--file \"$GITHUB_STEP_SUMMARY\"' for a GitHub Actions job summary.",
		Run: func(cmd *cobra.Command, args []string) {
			file, _ := cmd.Flags().GetString("file")
			report, ok := c.executionReport(cmd)
			if !ok {
				return
			}
			if file == "" {
				c.SetOutput("summary", report)
				c.Ok(fmt.Sprintf("pipeline %s execution '%s' summarized", fmtx.Quote(report.Pipeline), report.Execution.ID))
				return
			}
			if err := appendFile(file, report.Markdown()); err != nil {
				c.Error(fmt.Errorf("cannot write summary to '%s': %w", file, err))
				return
			}
			c.SetOutput("file", file)
			c.Ok(fmt.Sprintf("pipeline %s execution '%s' summary appended to '%s'", fmtx.Quote(report.Pipeline), report.Execution.ID, file))
		},
	}
	c.executionSelectFlags(cmd)
	cmd.Flags().String("file", "", "File to append the summary to as Markdown, else it is in the output field 'summary'")
	return cmd
}

func (c *CLI) cmExecutionReportCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "report",
		Short: "Write a JUnit XML report of an execution, for CI test reports",
		Long: "Write a JUnit XML report of an execution: a test case per step and per quality-gate metric.\n" +
			"A failed step, and a failed metric that is not informational nor overridden, is a failure; a step that did not run is skipped.",
		Run: func(cmd *cobra.Command, args []string) {
			file, _ := cmd.Flags().GetString("file")
			report, ok := c.executionReport(cmd)
			if !ok {
				return
			}
			data, err := report.JUnit(c.aem.CloudManager().ExecutionSettings().Status)
			if err == nil {
				err = os.WriteFile(file, data, 0o644)
			}
			if err != nil {
				c.Error(fmt.Errorf("cannot write JUnit report to '%s': %w", file, err))
				return
			}
			c.SetOutput("file", file)
			c.Ok(fmt.Sprintf("pipeline %s execution '%s' JUnit report written to '%s'", fmtx.Quote(report.Pipeline), report.Execution.ID, file))
		},
	}
	c.executionSelectFlags(cmd)
	cmd.Flags().String("file", "", "File to write the report to, e.g. 'cloudmanager-junit.xml'")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

// executionReport reads the selected execution with its metrics.
func (c *CLI) executionReport(cmd *cobra.Command) (cm.ExecutionReport, bool) {
	ctx := context.Background()
	client, program, pipeline, execution, ok := c.selectedExecution(ctx, cmd, 0)
	if !ok {
		return cm.ExecutionReport{}, false
	}
	if execution == nil {
		c.Error(fmt.Errorf("pipeline %s runs no execution; name one with '--execution'", fmtx.Quote(pipeline.Name)))
		return cm.ExecutionReport{}, false
	}
	c.executionURL(*program, *execution)
	c.SetOutput("execution", execution)
	return c.aem.CloudManager().ExecutionReport(ctx, client, *program, *pipeline, *execution), true
}

func (c *CLI) stepSelectFlag(cmd *cobra.Command) {
	cmd.Flags().String("step", "", "Step: <action>[:<environmentType>], e.g. 'build' or 'deploy:prod'")
	_ = cmd.MarkFlagRequired("step")
}

// selectedStep reads the selected execution and finds the step named by '--step'.
func (c *CLI) selectedStep(ctx context.Context, cmd *cobra.Command) (*cm.Client, *cm.Program, *cm.Pipeline, *cm.Execution, *cm.StepState, bool) {
	value, _ := cmd.Flags().GetString("step")
	selector, err := cm.ParseStepSelector(value)
	if err != nil {
		c.Error(err)
		return nil, nil, nil, nil, nil, false
	}
	client, program, pipeline, execution, ok := c.selectedExecution(ctx, cmd, 0)
	if !ok {
		return nil, nil, nil, nil, nil, false
	}
	if execution == nil {
		c.Error(fmt.Errorf("pipeline %s runs no execution; name one with '--execution'", fmtx.Quote(pipeline.Name)))
		return nil, nil, nil, nil, nil, false
	}
	step, err := cm.FindStep(*execution, selector)
	if err != nil {
		c.Error(err)
		return nil, nil, nil, nil, nil, false
	}
	return client, program, pipeline, execution, step, true
}

// appendFile appends text to a file, creating it when missing.
func appendFile(file, text string) error {
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

// failedStepLog logs the end of the failed step's log; a log that cannot be read is only mentioned, as the failure is reported anyway.
func (c *CLI) failedStepLog(ctx context.Context, client *cm.Client, err error) {
	step, tail, logErr := c.aem.CloudManager().FailedStepLog(ctx, client, err)
	switch {
	case step == nil:
	case logErr != nil:
		log.Warnf("step '%s' > cannot read its log: %s", step.Label(), logErr)
	default:
		excerpt := cix.Excerpt{Title: fmt.Sprintf("step '%s' log ends with", step.Label()), Lines: tail}
		log.WithField(cix.ExcerptField, excerpt).Errorf("step '%s' failed", step.Label())
	}
}

// logTarget is the file to write a log to, else the standard output. The file appears only when the log was read
// completely, so a failed read leaves no partial file behind; finish takes the read's error and returns the final one.
func logTarget(file string) (io.Writer, func(error) error, error) {
	if file == "" {
		return os.Stdout, func(err error) error { return err }, nil
	}
	part := file + ".part"
	f, err := os.Create(part)
	if err != nil {
		return nil, nil, fmt.Errorf("cannot create log file '%s': %w", part, err)
	}
	return f, func(err error) error {
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err == nil {
			err = os.Rename(part, file)
		}
		if err != nil {
			_ = os.Remove(part)
		}
		return err
	}, nil
}

func (c *CLI) cmExecutionDecisionCmd(decision string) *cobra.Command {
	short := map[string]string{
		cm.DecisionAdvance: "Let the waiting step of an execution go on",
		cm.DecisionCancel:  "Stop an execution at its current step",
	}[decision]
	long := map[string]string{
		cm.DecisionAdvance: "Let the waiting step of an execution go on: approve, start a managed deployment, resume a paused deployment,\n" +
			"or override the failed important metrics of a quality gate with '--override-metrics'.\n" +
			"With '--step' the command checks which step waits and is safe to repeat: a step already advanced is reported unchanged.",
		cm.DecisionCancel: "Stop an execution at its current step: reject an approval, stop a paused deployment, or cancel a running step.\n" +
			"An execution that is over, or a pipeline that runs none with '--current', is reported unchanged, so the command is safe to repeat.",
	}[decision] + "\nWhen Adobe changes what a step expects before AEM Compose follows, '--input-string' or '--input-file' sends a body of your own."
	cmd := &cobra.Command{
		Use:   decision,
		Short: short,
		Long:  long,
		Run: func(cmd *cobra.Command, args []string) {
			opts := cm.DecideOptions{Decision: decision}
			if value, _ := cmd.Flags().GetString("step"); value != "" {
				selector, err := cm.ParseStepSelector(value)
				if err != nil {
					c.Error(err)
					return
				}
				opts.Step = &selector
			}
			if decision == cm.DecisionAdvance {
				opts.OverrideMetrics, _ = cmd.Flags().GetBool("override-metrics")
			}
			if cmd.Flag("input-string").Changed || cmd.Flag("input-file").Changed {
				if err := c.ReadInput(&opts.Body); err != nil {
					c.Error(fmt.Errorf("cannot read the body of the decision: %w", err))
					return
				}
			}
			ctx, stop := interruptible()
			defer stop()
			client, program, pipeline, execution, ok := c.selectedExecution(ctx, cmd, 0)
			if !ok {
				return
			}
			if execution == nil {
				if decision == cm.DecisionCancel {
					c.Ok(fmt.Sprintf("pipeline %s runs no execution to cancel", fmtx.Quote(pipeline.Name)))
					return
				}
				c.Error(fmt.Errorf("pipeline %s runs no execution to advance", fmtx.Quote(pipeline.Name)))
				return
			}
			c.executionURL(*program, *execution)
			manager := c.aem.CloudManager()
			var decided cm.StepDecided
			var err error
			if decision == cm.DecisionCancel && opts.Step == nil && opts.Body == nil {
				decided, err = manager.CancelExecution(ctx, client, *pipeline, *execution, c.durationFlag(cmd, "timeout", "cm.execution.cancel_timeout"))
			} else {
				decided, err = manager.Decide(ctx, client, *pipeline, *execution, opts)
			}
			if decided.Step != nil {
				c.SetOutput("step", decided.Step)
			}
			if c.executionOutput(&decided.Execution, err) {
				return
			}
			c.Success(decisionMessage(pipeline.Name, decided, decision), decided.Changed)
		},
	}
	c.executionSelectFlags(cmd)
	cmd.Flags().String("step", "", "Step expected to be decided: <action>[:<environmentType>], e.g. 'approval' or 'deploy:prod'")
	if decision == cm.DecisionAdvance {
		cmd.Flags().Bool("override-metrics", false, "Override the failed important metrics of a waiting quality gate")
	} else {
		cmd.Flags().Duration("timeout", 0, "Without '--step', how long to wait for a step to run when none does yet (default 'cm.execution.cancel_timeout')")
	}
	return cmd
}

func decisionMessage(pipeline string, decided cm.StepDecided, decision string) string {
	if decided.Step == nil {
		return fmt.Sprintf("pipeline %s execution '%s' is %s", fmtx.Quote(pipeline), decided.Execution.ID, decided.Execution.Status)
	}
	verb := cm.Decided(decision)
	if !decided.Changed {
		return fmt.Sprintf("pipeline %s execution '%s' step '%s' is %s, nothing %s", fmtx.Quote(pipeline), decided.Execution.ID, decided.Step.Label(), decided.Step.Status, verb)
	}
	return fmt.Sprintf("pipeline %s execution '%s' step '%s' %s", fmtx.Quote(pipeline), decided.Execution.ID, decided.Step.Label(), verb)
}

func (c *CLI) executionSelectFlags(cmd *cobra.Command) {
	cmd.Flags().String("execution", "", "ID of the execution")
	cmd.Flags().Bool("current", false, "Use the execution the pipeline runs now")
	cmd.MarkFlagsMutuallyExclusive("execution", "current")
	cmd.MarkFlagsOneRequired("execution", "current")
}

func (c *CLI) executionAwaitFlags(cmd *cobra.Command) {
	cmd.Flags().String("until", cm.UntilFinished, "What to wait for: finished, waiting, step=<action>[:<environmentType>], step-finished=<action>[:<environmentType>], deploy-command=<type>:<instance>")
	cmd.Flags().Duration("timeout", 0, "How long to wait (default 'cm.execution.timeout')")
	cmd.Flags().StringSlice("auto-advance", nil, "Steps to advance when they wait, while awaiting: <action>[:<environmentType>], e.g. 'approval,managed'")
	cmd.Flags().Bool("override-metrics", false, "With '--auto-advance' of a quality gate, override its failed important metrics")
}

// autoAdvance builds the advancer of '--auto-advance'; nil, which advances nothing, without the flag.
func (c *CLI) autoAdvance(ctx context.Context, cmd *cobra.Command, client *cm.Client, pipeline cm.Pipeline, until cm.ExecutionUntil) (*cm.AutoAdvancer, bool) {
	values, _ := cmd.Flags().GetStringSlice("auto-advance")
	if len(values) == 0 {
		if cmd.Flags().Changed("override-metrics") {
			c.Error(fmt.Errorf("flag 'override-metrics' needs '--auto-advance' of a quality gate"))
			return nil, false
		}
		return nil, true
	}
	steps := make([]cm.StepSelector, 0, len(values))
	for _, value := range values {
		selector, err := cm.ParseStepSelector(value)
		if err != nil {
			c.Error(err)
			return nil, false
		}
		steps = append(steps, selector)
	}
	overrideMetrics, _ := cmd.Flags().GetBool("override-metrics")
	advancer, err := c.aem.CloudManager().NewAutoAdvancer(ctx, client, pipeline, steps, overrideMetrics, until)
	if err != nil {
		c.Error(err)
		return nil, false
	}
	return advancer, true
}

// selectedExecution reads the execution named by '--execution', or the current one with '--current' (nil when the pipeline is idle,
// unless waitStart is given and an execution starts within it).
func (c *CLI) selectedExecution(ctx context.Context, cmd *cobra.Command, waitStart time.Duration) (*cm.Client, *cm.Program, *cm.Pipeline, *cm.Execution, bool) {
	manager := c.aem.CloudManager()
	client, program, pipeline, err := manager.FindPipeline(ctx, "", "")
	if err != nil {
		c.Error(err)
		return nil, nil, nil, nil, false
	}
	var execution *cm.Execution
	if id, _ := cmd.Flags().GetString("execution"); id != "" {
		execution, err = client.Execution(ctx, *pipeline, id)
	} else if execution, err = client.CurrentExecution(ctx, *pipeline); err == nil && execution == nil && waitStart > 0 {
		execution, err = manager.AwaitStart(ctx, client, *pipeline, waitStart)
	}
	if err != nil {
		c.Error(err)
		return nil, nil, nil, nil, false
	}
	return client, program, pipeline, execution, true
}

func (c *CLI) executionUntil(cmd *cobra.Command) (cm.ExecutionUntil, bool) {
	value, _ := cmd.Flags().GetString("until")
	until, err := cm.ParseExecutionUntil(value)
	if err != nil {
		c.Error(err)
		return until, false
	}
	return until, true
}

// executionURL logs and outputs where the execution is seen in Cloud Manager, so a person can follow it there.
func (c *CLI) executionURL(program cm.Program, execution cm.Execution) {
	if url := c.aem.CloudManager().ExecutionURL(program, execution); url != "" {
		c.SetOutput("url", url)
		log.Infof("execution '%s' > see %s", execution.ID, url)
	}
}

// stepOutput sets the execution, the step and the link, as every command on a step does.
func (c *CLI) stepOutput(program cm.Program, execution cm.Execution, step cm.StepState) {
	c.executionURL(program, execution)
	c.SetOutput("execution", execution)
	c.SetOutput("step", step)
}

// executionOutput sets the execution and its steps, also when awaiting it failed; it tells whether there was an error.
func (c *CLI) executionOutput(execution *cm.Execution, err error) bool {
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

// intFlag is the flag when given, else the config value of key.
func (c *CLI) intFlag(cmd *cobra.Command, name, key string) int {
	if cmd.Flags().Changed(name) {
		value, _ := cmd.Flags().GetInt(name)
		return value
	}
	return c.config.Values().GetInt(key)
}

// interruptible is a context done on Ctrl+C or when a CI job is cancelled (SIGTERM), so a wait ends with a hint instead of being killed.
func interruptible() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// cmRunPublish publishes the directory of 'pipeline run --publish' to the branch the run builds, once the pipeline is free;
// nil without the flag. The pipeline is updated to its state after publishing.
func (c *CLI) cmRunPublish(ctx context.Context, cmd *cobra.Command, client *cm.Client, pipeline *cm.Pipeline, opts cm.RunOptions) (*cm.Publication, bool) {
	if !cmd.Flags().Changed("publish") {
		return nil, true
	}
	dir, _ := cmd.Flags().GetString("publish")
	publication, fresh, err := c.aem.CloudManager().PublishForRun(ctx, client, *pipeline, dir, opts)
	if err != nil {
		c.Error(err)
		return nil, false
	}
	*pipeline = *fresh
	log.Info(publicationMessage(*publication))
	c.SetOutput("publication", publication)
	return publication, true
}

// publicationMessage says where the snapshot is and whether it was pushed.
func publicationMessage(publication cm.Publication) string {
	if !publication.Changed {
		return fmt.Sprintf("repository %s branch '%s' already holds the snapshot at commit '%s'", fmtx.Quote(publication.Repository), publication.Branch, publication.Commit)
	}
	return fmt.Sprintf("repository %s branch '%s' published at commit '%s'", fmtx.Quote(publication.Repository), publication.Branch, publication.Commit)
}
