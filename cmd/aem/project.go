package main

import (
	"fmt"
	"github.com/spf13/cobra"
	"github.com/wttech/aemc/pkg/project"
	"strings"
)

func (c *CLI) projectCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "project",
		Short:   "Manage project files",
		Aliases: []string{"prj"},
	}
	cmd.AddCommand(c.projectInitCmd())
	cmd.AddCommand(c.projectScaffoldCmd())

	return cmd
}

const (
	projectKindFlag   = "project-kind"
	projectRunnerFlag = "runner"
)

func (c *CLI) projectScaffoldCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "scaffold",
		Aliases: []string{"setup"},
		Short:   "Scaffold required files in the project",
		Run: func(cmd *cobra.Command, args []string) {
			kindName, _ := cmd.Flags().GetString(projectKindFlag)
			kind, err := c.aem.Project().KindDetermine(kindName)
			if err != nil {
				c.Error(err)
				return
			}
			if kind == project.KindUnknown {
				c.Fail(fmt.Sprintf("project kind cannot be determined; specify it with flag '--%s=[%s]'", projectKindFlag, strings.Join(project.KindStrings(), "|")))
				return
			}

			runnerName, _ := cmd.Flags().GetString(projectRunnerFlag)
			runner, err := project.RunnerOf(runnerName)
			if err != nil {
				c.Error(err)
				return
			}

			changed, err := c.aem.Project().ScaffoldWithChanged(kind, runner)
			if err != nil {
				c.Error(err)
				return
			}

			c.SetOutput("gettingStarted", c.aem.Project().ScaffoldGettingStarted(runner))

			if changed {
				c.Changed("project files scaffolded")
			} else {
				c.Ok("project files already scaffolded")
			}
		},
	}
	cmd.Flags().String(projectKindFlag, project.KindAuto, fmt.Sprintf("Type of AEM to work with (%s)", strings.Join(project.KindStrings(), "|")))
	cmd.Flags().String(projectRunnerFlag, string(project.RunnerDefault), fmt.Sprintf("Tool running the project tasks and installing its tools (%s); see 'Choosing a task runner' in docs/project.md of AEM Compose for a comparison", strings.Join(project.RunnerStrings(), "|")))
	return cmd
}

func (c *CLI) projectInitCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "init",
		Aliases: []string{"initialize"},
		Short:   "Prepare vendor tools for the project",
		Run: func(cmd *cobra.Command, args []string) {
			if !c.aem.Project().IsScaffolded() {
				c.Fail(fmt.Sprintf("project need to be scaffolded before running initialization"))
				return
			}

			c.SetOutput("gettingStarted", c.aem.Project().InitGettingStartedError())

			changed, err := c.aem.Project().InitWithChanged()
			if err != nil {
				c.Error(err)
				return
			}

			c.SetOutput("gettingStarted", c.aem.Project().InitGettingStartedSuccess())

			if changed {
				c.Changed("project initialized")
			} else {
				c.Ok("project already initialized")
			}
		},
	}
	return cmd
}
