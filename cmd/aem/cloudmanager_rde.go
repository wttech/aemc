package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/samber/lo"
	"github.com/spf13/cobra"
	"github.com/wttech/aemc/pkg/cm"
	"github.com/wttech/aemc/pkg/common/fmtx"
	"github.com/wttech/aemc/pkg/devconsole"
	"github.com/wttech/aemc/pkg/rde"
)

func (c *CLI) cmRDECmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "rde",
		Short: "Develop on a Rapid Development Environment",
		Long: "Install artifacts on a Rapid Development Environment (RDE), read what it has installed and follow its logs, as Adobe's 'aio aem rde' plugin does.\n" +
			"The RDE is the environment named with '--environment' or 'cm.environment.default'. Its API is undocumented; see 'Rapid Development Environments' in docs/cloudmanager.md of AEM Compose.",
	}
	cmd.AddCommand(c.cmRDEStatusCmd())
	cmd.AddCommand(c.cmRDEHistoryCmd())
	cmd.AddCommand(c.cmRDEInstallCmd())
	cmd.AddCommand(c.cmRDEDeleteCmd())
	cmd.AddCommand(c.cmRDERestartCmd())
	cmd.AddCommand(c.cmRDEResetCmd())
	cmd.AddCommand(c.cmRDELogsCmd())
	return cmd
}

func (c *CLI) findRDE(ctx context.Context) (*cm.Client, *cm.Environment, *rde.RDE, bool) {
	client, environment, env, err := c.aem.CloudManager().FindRDE(ctx, "", "")
	if err != nil {
		c.Error(err)
		return nil, nil, nil, false
	}
	return client, environment, env, true
}

func (c *CLI) cmRDEStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "List the OSGi bundles and configurations the RDE has installed, per service",
		Run: func(cmd *cobra.Command, args []string) {
			ctx := context.Background()
			_, _, env, ok := c.findRDE(ctx)
			if !ok {
				return
			}
			artifacts, err := env.Status(ctx)
			if err != nil {
				c.Error(err)
				return
			}
			c.SetOutput("status", artifacts.Status)
			c.SetOutput("artifacts", artifacts.Items)
			c.Ok(fmt.Sprintf("RDE %s is %s; artifact(s) installed (%d)", fmtx.Quote(env.Name), artifacts.Status, len(artifacts.Items)))
		},
	}
}

func (c *CLI) cmRDEHistoryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "history",
		Short: "List the updates of the RDE, or read one with its log",
		Run: func(cmd *cobra.Command, args []string) {
			ctx := context.Background()
			_, _, env, ok := c.findRDE(ctx)
			if !ok {
				return
			}
			if id, _ := cmd.Flags().GetString("update"); id != "" {
				update, err := env.Update(ctx, id)
				if err != nil {
					c.Error(err)
					return
				}
				c.SetOutput("update", update)
				c.Ok(fmt.Sprintf("RDE %s update '%s' read: %s %s", fmtx.Quote(env.Name), update.ID, update.Label(), update.Status))
				return
			}
			status, updates, err := env.History(ctx)
			if err != nil {
				c.Error(err)
				return
			}
			c.SetOutput("status", status)
			c.SetOutput("updates", updates)
			c.Ok(fmt.Sprintf("RDE %s update(s) listed (%d)", fmtx.Quote(env.Name), len(updates)))
		},
	}
	cmd.Flags().String("update", "", "ID of the update to read with its log")
	return cmd
}

func (c *CLI) cmRDEInstallCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "install <file|directory|url>",
		Short: "Install an artifact on the RDE and await its update",
		Long: "Install a content package, an OSGi bundle (.jar), an OSGi configuration (.json named after its PID), a content file or content XML, a dispatcher configuration,\n" +
			"a frontend or an environment configuration.\n" +
			"A content file or content XML (.xml, such as '.content.xml') is put at the repository path given by '--path', or told from where it lies under 'jcr_root'.\n" +
			"A dispatcher configuration or a built frontend may be given as a directory; it is zipped. An http(s) address is downloaded first.\n" +
			"The type is told from the file unless '--type' names it. The update is awaited; a failed one exits with 2, a busy RDE with 5.",
		Args: cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			ctx, stop := interruptible()
			defer stop()
			kind, _ := cmd.Flags().GetString("type")
			path, _ := cmd.Flags().GetString("path")
			service, ok := c.rdeServiceFlag(cmd)
			if !ok {
				return
			}
			force, _ := cmd.Flags().GetBool("force")
			restart, _ := cmd.Flags().GetBool("restart")
			timeout := c.durationFlag(cmd, "timeout", "cm.rde.timeout")
			_, _, env, ok := c.findRDE(ctx)
			if !ok {
				return
			}
			source, err := rde.Prepare(args[0], kind, path, env.Upload)
			if err != nil {
				c.Error(err)
				return
			}
			defer func() { _ = source.Close() }()
			update, err := env.Install(ctx, *source, rde.InstallOptions{Service: service, Force: force, Timeout: timeout})
			if update != nil {
				c.SetOutput("update", update)
			}
			if err != nil {
				c.Error(err)
				return
			}
			if restart {
				if err := env.Restart(ctx, timeout); err != nil {
					c.Error(err)
					return
				}
			}
			c.Changed(fmt.Sprintf("RDE %s %s '%s' installed (update '%s' %s)", fmtx.Quote(env.Name), source.Type, source.Name, update.ID, update.Status))
		},
	}
	cmd.Flags().String("type", "", fmt.Sprintf("Type of the artifact: %s (default: told from the file)", strings.Join(devconsole.ArtifactTypes(), ", ")))
	cmd.Flags().String("path", "", "Repository path of a content file or content XML, e.g. '/content/dam/acme/logo.png' (default: told from where it lies under 'jcr_root')")
	cmd.Flags().String("service", "", "Service to install on: author or publish (default: both)")
	cmd.Flags().Bool("force", false, "Install even while the RDE waits for the upload of an earlier installation")
	cmd.Flags().Bool("restart", false, "Restart the RDE after the installation, for the rare change that needs it")
	cmd.Flags().Duration("timeout", 0, "How long to wait (default 'cm.rde.timeout')")
	return cmd
}

func (c *CLI) cmRDEDeleteCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "delete <bundle symbolic name|configuration PID>",
		Short: "Delete an installed OSGi bundle or configuration from the RDE",
		Long:  "Delete every installed OSGi bundle (by symbolic name, optionally followed by '-<version>') or configuration (by PID) the argument names, on both services unless '--service' names one.",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			ctx, stop := interruptible()
			defer stop()
			kind, _ := cmd.Flags().GetString("type")
			if kind != "" && kind != devconsole.ArtifactBundle && kind != devconsole.ArtifactConfig {
				c.Error(fmt.Errorf("flag 'type' must be %s or %s", devconsole.ArtifactBundle, devconsole.ArtifactConfig))
				return
			}
			service, ok := c.rdeServiceFlag(cmd)
			if !ok {
				return
			}
			force, _ := cmd.Flags().GetBool("force")
			_, _, env, ok := c.findRDE(ctx)
			if !ok {
				return
			}
			updates, err := env.Delete(ctx, args[0], rde.DeleteOptions{Service: service, Type: kind, Force: force, Timeout: c.durationFlag(cmd, "timeout", "cm.rde.timeout")})
			c.SetOutput("updates", updates)
			if err != nil {
				c.Error(err)
				return
			}
			if len(updates) == 0 {
				c.Ok(fmt.Sprintf("RDE %s has no artifact '%s' installed; nothing to delete", fmtx.Quote(env.Name), args[0]))
				return
			}
			c.Changed(fmt.Sprintf("RDE %s '%s' deleted (%d)", fmtx.Quote(env.Name), args[0], len(updates)))
		},
	}
	cmd.Flags().String("type", "", fmt.Sprintf("Type of the artifact: %s or %s (default: both)", devconsole.ArtifactBundle, devconsole.ArtifactConfig))
	cmd.Flags().String("service", "", "Service to delete from: author or publish (default: both)")
	cmd.Flags().Bool("force", false, "Delete even while the RDE waits for the upload of an installation")
	cmd.Flags().Duration("timeout", 0, "How long to wait (default 'cm.rde.timeout')")
	return cmd
}

func (c *CLI) cmRDERestartCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "restart",
		Short: "Restart the author and publish of the RDE and await them running",
		Run: func(cmd *cobra.Command, args []string) {
			ctx, stop := interruptible()
			defer stop()
			_, _, env, ok := c.findRDE(ctx)
			if !ok {
				return
			}
			if err := env.Restart(ctx, c.durationFlag(cmd, "timeout", "cm.rde.timeout")); err != nil {
				c.Error(err)
				return
			}
			c.Changed(fmt.Sprintf("RDE %s restarted", fmtx.Quote(env.Name)))
		},
	}
	cmd.Flags().Duration("timeout", 0, "How long to wait (default 'cm.rde.timeout')")
	return cmd
}

func (c *CLI) cmRDEResetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "reset",
		Short: "Reset the RDE to its initial state and await it ready",
		Long: "Remove everything installed on the RDE, content included, and await it ready; it cannot be undone, so it is confirmed in a terminal, or with '--yes' elsewhere.\n" +
			"'--keep-mutable-content' keeps the content; '--force' builds the base repository anew instead of reusing it, which takes longer.",
		Run: func(cmd *cobra.Command, args []string) {
			ctx, stop := interruptible()
			defer stop()
			keep, _ := cmd.Flags().GetBool("keep-mutable-content")
			force, _ := cmd.Flags().GetBool("force")
			timeout := c.durationFlag(cmd, "timeout", "cm.rde.timeout")
			client, environment, env, ok := c.findRDE(ctx)
			if !ok {
				return
			}
			if err := c.confirm(cmd, fmt.Sprintf("Resetting RDE %s", fmtx.Quote(env.Name))); err != nil {
				c.Error(err)
				return
			}
			if keep || force {
				if err := env.ResetRuntime(ctx, keep, force, timeout); err != nil {
					c.Error(err)
					return
				}
				c.Changed(fmt.Sprintf("RDE %s reset", fmtx.Quote(env.Name)))
				return
			}
			reset, err := c.aem.CloudManager().ResetRDE(ctx, client, *environment, timeout)
			if reset != nil {
				c.SetOutput("environment", reset)
			}
			if err != nil {
				c.Error(err)
				return
			}
			c.Changed(fmt.Sprintf("RDE %s reset", fmtx.Quote(env.Name)))
		},
	}
	cmd.Flags().Bool("keep-mutable-content", false, "Keep the content, removing only the code and configuration")
	cmd.Flags().Bool("force", false, "Build the base repository anew instead of reusing it; slower, for when a reset does not help")
	cmd.Flags().Duration("timeout", 0, "How long to wait (default 'cm.rde.timeout')")
	addYesFlag(cmd)
	return cmd
}

func (c *CLI) cmRDELogsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "logs",
		Short: "Follow the log of an RDE service",
		Long: "Follow what the loggers log on a service until Ctrl+C or '--duration', from the moment the command starts.\n" +
			"The RDE holds only a few log configurations per service; the one made here is removed at the end, '--replace' removes the oldest when none is free.\n" +
			"The log is written to '--file', else to the standard output, which needs the text output format.",
		Run: func(cmd *cobra.Command, args []string) {
			file, _ := cmd.Flags().GetString("file")
			if file == "" && c.outputFormat != fmtx.Text {
				c.Error(fmt.Errorf("flag 'file' is needed with output format '%s', as the log would mix with the output", c.outputFormat))
				return
			}
			service, ok := c.rdeServiceFlag(cmd)
			if !ok {
				return
			}
			values, _ := cmd.Flags().GetStringArray("logger")
			loggers := make([]devconsole.Logger, 0, len(values))
			for _, value := range values {
				logger, err := rde.ParseLogger(value)
				if err != nil {
					c.Error(err)
					return
				}
				loggers = append(loggers, logger)
			}
			format, _ := cmd.Flags().GetString("format")
			replace, _ := cmd.Flags().GetBool("replace")
			duration, _ := cmd.Flags().GetDuration("duration")
			ctx, stop := interruptible()
			defer stop()
			_, _, env, ok := c.findRDE(ctx)
			if !ok {
				return
			}
			out, finish, err := logTarget(file)
			if err != nil {
				c.Error(err)
				return
			}
			lines := 0
			err = env.FollowLog(ctx, rde.LogOptions{Service: service, Loggers: loggers, Format: format, Replace: replace, Duration: duration}, func(line string) {
				lines++
				_, _ = fmt.Fprintln(out, line)
			})
			if err = finish(err); err != nil {
				c.Error(err)
				return
			}
			if file != "" {
				c.SetOutput("file", file)
			}
			c.Ok(fmt.Sprintf("RDE %s %s log followed (%d line(s))", fmtx.Quote(env.Name), service, lines))
		},
	}
	cmd.Flags().String("service", "author", "Service whose log to follow: author or publish")
	cmd.Flags().StringArray("logger", nil, "Logger to follow as '<level>=<package or class>', e.g. 'debug=com.acme'; repeatable (default: 'info=' for the root logger)")
	cmd.Flags().String("format", "", "Logback pattern of a line, e.g. '%d{HH:mm:ss.SSS} *%level* %logger %msg%n' (default: the RDE's)")
	cmd.Flags().Bool("replace", false, "Remove the oldest log configuration of the service when it holds as many as it can")
	cmd.Flags().Duration("duration", 0, "How long to follow (default: until interrupted)")
	cmd.Flags().String("file", "", "File to write the log to")
	return cmd
}

func (c *CLI) rdeServiceFlag(cmd *cobra.Command) (string, bool) {
	service, _ := cmd.Flags().GetString("service")
	if service != "" && !lo.Contains(rde.Services, service) {
		c.Error(fmt.Errorf("flag 'service' must be one of: %s", strings.Join(rde.Services, ", ")))
		return "", false
	}
	return service, true
}
