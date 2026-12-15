package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"
	"github.com/wttech/aemc/pkg/cm"
	"github.com/wttech/aemc/pkg/common/fmtx"
)

func (c *CLI) cmEnvironmentLogCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "log",
		Short: "List, download and follow the logs of the environment",
		Long: "List, download and follow the logs Cloud Manager keeps of the environment's services for the last days (UTC),\n" +
			"e.g. the error log of the publish service. 'environment read' shows the logs the environment keeps.",
	}
	cmd.AddCommand(c.cmEnvironmentLogListCmd())
	cmd.AddCommand(c.cmEnvironmentLogDownloadCmd())
	cmd.AddCommand(c.cmEnvironmentLogTailCmd())
	return cmd
}

func (c *CLI) cmEnvironmentLogListCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List the logs of the environment by day",
		Run: func(cmd *cobra.Command, args []string) {
			services, _ := cmd.Flags().GetStringSlice("service")
			names, _ := cmd.Flags().GetStringSlice("name")
			days, _ := cmd.Flags().GetInt("days")
			ctx := context.Background()
			logs, err := c.aem.CloudManager().EnvironmentLogs(ctx, "", "")
			if err != nil {
				c.Error(err)
				return
			}
			files, err := logs.List(ctx, cm.LogQuery{Services: services, Names: names, Days: days})
			if err != nil {
				c.Error(err)
				return
			}
			c.SetOutput("logs", files)
			c.Ok(fmt.Sprintf("log(s) of environment %s listed (%d)", fmtx.Quote(logs.Environment.Name), len(files)))
		},
	}
	cmd.Flags().StringSlice("service", nil, "Services, e.g. 'publish,dispatcher' (default: all)")
	cmd.Flags().StringSlice("name", nil, "Log names, e.g. 'aemerror' (default: all)")
	cmd.Flags().Int("days", cm.LogDaysMin, fmt.Sprintf("Days back, %d-%d; 1 is today and yesterday", cm.LogDaysMin, cm.LogDaysMax))
	return cmd
}

func (c *CLI) cmEnvironmentLogDownloadCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "download",
		Short: "Download a log of the environment",
		Long: "Download a log of a service: the newest day, the day of '--date', or the last '--days' one after another, oldest first.\n" +
			"The newest day is read as it is being written, so it is complete up to now.\n" +
			"The log is written to '--file', else to the standard output, which needs the text output format.",
		Run: func(cmd *cobra.Command, args []string) {
			option, file, ok := c.logOptionFlags(cmd)
			if !ok {
				return
			}
			date, _ := cmd.Flags().GetString("date")
			days, _ := cmd.Flags().GetInt("days")
			if date != "" {
				if _, err := time.Parse(cm.LogDateLayout, date); err != nil {
					c.Error(fmt.Errorf("flag 'date' needs a day like '2026-12-31', not '%s'", date))
					return
				}
			}
			ctx, stop := interruptible()
			defer stop()
			logs, err := c.aem.CloudManager().EnvironmentLogs(ctx, "", "")
			if err != nil {
				c.Error(err)
				return
			}
			out, finish, err := logTarget(file)
			if err != nil {
				c.Error(err)
				return
			}
			files, err := logs.Download(ctx, option, cm.DownloadOptions{Date: date, Days: days}, out)
			if err = finish(err); err != nil {
				c.Error(err)
				return
			}
			// a log written to the console is the output itself; fields after it would mix with it
			if file != "" {
				c.SetOutput("logs", files)
				c.SetOutput("file", file)
			}
			c.Ok(fmt.Sprintf("environment %s log %s downloaded (%d day(s))", fmtx.Quote(logs.Environment.Name), option, len(files)))
		},
	}
	c.logOptionFlagsDefine(cmd)
	cmd.Flags().String("date", "", "Day (UTC) of the log, e.g. '2026-12-31' (default: the newest)")
	cmd.Flags().Int("days", 0, fmt.Sprintf("Days back, %d-%d, downloaded one after another; 1 is today and yesterday", cm.LogDaysMin, cm.LogDaysMax))
	cmd.MarkFlagsMutuallyExclusive("date", "days")
	return cmd
}

func (c *CLI) cmEnvironmentLogTailCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "tail",
		Short: "Follow a log of the environment as it is written",
		Long: "Show the last lines of a log of a service, then what is added to it, also on the next days, until interrupted (Ctrl+C).\n" +
			"The log is written to '--file', else to the standard output, which needs the text output format.",
		Run: func(cmd *cobra.Command, args []string) {
			option, file, ok := c.logOptionFlags(cmd)
			if !ok {
				return
			}
			lines := c.intFlag(cmd, "lines", "cm.environment.log.tail_lines")
			ctx, stop := interruptible()
			defer stop()
			logs, err := c.aem.CloudManager().EnvironmentLogs(ctx, "", "")
			if err != nil {
				c.Error(err)
				return
			}
			out, finish, err := followedLogTarget(file)
			if err != nil {
				c.Error(err)
				return
			}
			if err = finish(logs.Tail(ctx, option, lines, out)); err != nil {
				c.Error(err)
				return
			}
			if file != "" {
				c.SetOutput("file", file)
			}
			c.Ok(fmt.Sprintf("environment %s log %s followed", fmtx.Quote(logs.Environment.Name), option))
		},
	}
	c.logOptionFlagsDefine(cmd)
	cmd.Flags().Int("lines", 0, "Lines shown before following (default 'cm.environment.log.tail_lines')")
	return cmd
}

func (c *CLI) logOptionFlagsDefine(cmd *cobra.Command) {
	cmd.Flags().String("service", "", "Service, e.g. 'author', 'publish', 'dispatcher' or 'preview_publish'")
	cmd.Flags().String("name", "", "Log name, e.g. 'aemerror', 'aemaccess', 'aemrequest', 'httpderror', 'httpdaccess', 'aemdispatcher' or 'cdn'")
	cmd.Flags().String("file", "", "File to write the log to")
	_ = cmd.MarkFlagRequired("service")
	_ = cmd.MarkFlagRequired("name")
}

// logOptionFlags reads the log selected by flags and where it goes; a log on the standard output is the output itself,
// so it needs the text format.
func (c *CLI) logOptionFlags(cmd *cobra.Command) (cm.LogOption, string, bool) {
	service, _ := cmd.Flags().GetString("service")
	name, _ := cmd.Flags().GetString("name")
	file, _ := cmd.Flags().GetString("file")
	if file == "" && c.outputFormat != fmtx.Text {
		c.Error(fmt.Errorf("flag 'file' is needed with output format '%s', as the log would mix with the output", c.outputFormat))
		return cm.LogOption{}, "", false
	}
	return cm.LogOption{Service: service, Name: name}, file, true
}

// followedLogTarget is where a followed log goes: the standard output, or a file written as the log grows, so it can be
// watched meanwhile, unlike a download, which appears only once complete.
func followedLogTarget(file string) (io.Writer, func(error) error, error) {
	if file == "" {
		return os.Stdout, func(err error) error { return err }, nil
	}
	f, err := os.Create(file)
	if err != nil {
		return nil, nil, fmt.Errorf("cannot create log file '%s': %w", file, err)
	}
	return f, func(err error) error {
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		return err
	}, nil
}
