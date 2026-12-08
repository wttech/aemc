package main

import (
	"fmt"
	"strings"

	"github.com/samber/lo"
	"github.com/spf13/cobra"
	"github.com/wttech/aemc/pkg"
)

const cloudExperimentalNote = "Experimental: uses the undocumented AEM Developer Console API, available for sandbox programs."

func (c *CLI) instanceHibernateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "hibernate",
		Short: "Hibernates the AEM as a Cloud Service environment(s) of the instance(s)",
		Long:  "Hibernates the AEM as a Cloud Service environment(s) of the instance(s), each environment once.\n" + cloudExperimentalNote,
		Run: func(cmd *cobra.Command, args []string) {
			_, environments, ok := c.cloudEnvironments()
			if !ok {
				return
			}
			await, _ := cmd.Flags().GetBool("await")
			var hibernated []string
			for _, environment := range environments {
				changed, err := environment.Hibernate()
				if err != nil {
					c.Error(err)
					return
				}
				if changed {
					hibernated = append(hibernated, environment.Name())
				}
				if await {
					if err := environment.AwaitHibernated(); err != nil {
						c.Error(err)
						return
					}
				}
			}
			c.SetOutput("hibernated", hibernated)
			if len(hibernated) > 0 {
				c.Changed(fmt.Sprintf("environment(s) hibernated: %s", strings.Join(hibernated, ", ")))
			} else {
				c.Ok("no environment(s) to hibernate")
			}
		},
	}
	cmd.Flags().Bool("await", false, "Wait until the environment(s) sleep")
	return cmd
}

func (c *CLI) instanceDehibernateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "dehibernate",
		Aliases: []string{"wake"},
		Short:   "Wakes the hibernated AEM as a Cloud Service environment(s) of the instance(s)",
		Long:    "Wakes the hibernated AEM as a Cloud Service environment(s) of the instance(s), each environment once.\n" + cloudExperimentalNote,
		Run: func(cmd *cobra.Command, args []string) {
			await, _ := cmd.Flags().GetBool("await")
			until, _ := cmd.Flags().GetString("until")
			if !lo.Contains(pkg.ReleaseUntilValues(), until) {
				c.Error(fmt.Errorf("flag 'until' must be one of: %s", strings.Join(pkg.ReleaseUntilValues(), ", ")))
				return
			}
			instances, environments, ok := c.cloudEnvironments()
			if !ok {
				return
			}
			var woken []string
			for _, environment := range environments {
				changed, err := environment.Dehibernate()
				if err != nil {
					c.Error(err)
					return
				}
				if changed {
					woken = append(woken, environment.Name())
				}
				if await {
					if err := environment.AwaitRunning(until); err != nil {
						c.Error(err)
						return
					}
					if err := c.aem.InstanceManager().Await(awaitedInstances(environment.Instances(instances), until)); err != nil {
						c.Error(err)
						return
					}
				}
			}
			c.SetOutput("dehibernated", woken)
			if len(woken) > 0 {
				c.Changed(fmt.Sprintf("environment(s) dehibernated: %s", strings.Join(woken, ", ")))
			} else {
				c.Ok("no environment(s) to dehibernate")
			}
		},
	}
	cmd.Flags().Bool("await", false, "Wait until the environment(s) run and the instance(s) are ready")
	cmd.Flags().String("until", pkg.ReleaseUntilAll, fmt.Sprintf("What to wait for with --await: %s", strings.Join(pkg.ReleaseUntilValues(), ", ")))
	return cmd
}

// cloudEnvironments selects the instances and groups them by AEM as a Cloud Service environment.
func (c *CLI) cloudEnvironments() ([]pkg.Instance, []pkg.CloudEnvironment, bool) {
	instances, err := c.aem.InstanceManager().Some()
	if err != nil {
		c.Error(err)
		return nil, nil, false
	}
	environments, err := c.aem.InstanceManager().CloudEnvironments(instances)
	if err != nil {
		c.Error(err)
		return nil, nil, false
	}
	return instances, environments, true
}

// awaitedInstances are the instances whose tier was awaited: all of them for the whole release.
func awaitedInstances(instances []pkg.Instance, until string) []pkg.Instance {
	if until == pkg.ReleaseUntilAll {
		return instances
	}
	return lo.Filter(instances, func(i pkg.Instance, _ int) bool {
		host, ok := i.CloudHost()
		return ok && string(host.Service) == until
	})
}
