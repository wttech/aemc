package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/wttech/aemc/pkg/cdn"
)

func (c *CLI) cmCDNCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cdn",
		Short: "Purge the CDN cache of an environment",
	}
	cmd.AddCommand(c.cmCDNPurgeCmd())
	return cmd
}

func (c *CLI) cmCDNPurgeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "purge",
		Short: "Purge paths, surrogate keys or everything from the CDN cache",
		Long: "Purge the CDN cache in front of an environment's publish or preview tier, or of another domain of the service ('--domain').\n" +
			"The purge key is the one of the 'purge' authenticator in the project's 'cdn.yaml'. It is taken from 'cm.cdn.purge.key'\n" +
			"(AEM_CM_CDN_PURGE_KEY), typed without echo in a terminal or read from standard input; never from a flag.\n" +
			"Purging everything sends every request to the origin until the cache fills again, so it is confirmed in a terminal, or with '--yes' elsewhere.",
		Run: func(cmd *cobra.Command, args []string) {
			ctx, stop := interruptible()
			defer stop()
			target := cdn.Target{}
			target.Paths, _ = cmd.Flags().GetStringSlice("path")
			target.SurrogateKeys, _ = cmd.Flags().GetStringSlice("surrogate-key")
			target.All, _ = cmd.Flags().GetBool("all")
			target.Soft, _ = cmd.Flags().GetBool("soft")
			if err := target.Validate(); err != nil {
				c.Error(err)
				return
			}
			manager := c.aem.CloudManager()
			url, err := c.cdnURL(cmd)
			if err != nil {
				c.Error(err)
				return
			}
			if target.All {
				if err := c.confirm(cmd, fmt.Sprintf("Purging everything from the CDN cache of '%s'", url)); err != nil {
					c.Error(err)
					return
				}
			}
			key := manager.CDNPurgeKey()
			if key == "" {
				if key, err = readSecret("purge key"); err != nil {
					c.Error(err)
					return
				}
				if key == "" {
					c.Error(fmt.Errorf("no purge key given; set AEM_CM_CDN_PURGE_KEY ('cm.cdn.purge.key'), type it when asked, or pipe it in"))
					return
				}
			}
			purged, err := manager.CDNPurger().Purge(ctx, url, key, target)
			if len(purged) > 0 {
				c.SetOutput("purged", purged)
			}
			if err != nil {
				c.Error(err)
				return
			}
			c.Changed(fmt.Sprintf("CDN cache of '%s' purged (%s)", url, describeTarget(target)))
		},
	}
	cmd.Flags().StringSlice("path", nil, "Path to purge, e.g. '/content/site/en.html'; repeat or separate with commas")
	cmd.Flags().StringSlice("surrogate-key", nil, "Surrogate key to purge; repeat or separate with commas")
	cmd.Flags().Bool("all", false, "Purge everything")
	cmd.Flags().Bool("soft", false, "Mark content stale instead of removing it, so the CDN may still serve it while fetching it again")
	cmd.Flags().String("tier", "publish", "Tier of the environment: publish or preview")
	cmd.Flags().String("domain", "", "Another domain of the service to purge, e.g. 'www.example.com'; then no Cloud Manager credential is needed")
	addYesFlag(cmd)
	return cmd
}

// cdnURL is the address of the domain named with '--domain', or of the tier of the environment.
func (c *CLI) cdnURL(cmd *cobra.Command) (string, error) {
	domain, _ := cmd.Flags().GetString("domain")
	if domain != "" {
		if strings.Contains(domain, "/") {
			return "", fmt.Errorf("domain '%s' must be a host name only, e.g. 'www.example.com'", domain)
		}
		return "https://" + domain, nil
	}
	tier, _ := cmd.Flags().GetString("tier")
	ctx, stop := interruptible()
	defer stop()
	return c.aem.CloudManager().CDNURL(ctx, "", "", tier)
}

func describeTarget(target cdn.Target) string {
	var parts []string
	if target.All {
		return "everything"
	}
	if n := len(target.Paths); n > 0 {
		parts = append(parts, fmt.Sprintf("%d path(s)", n))
	}
	if n := len(target.SurrogateKeys); n > 0 {
		parts = append(parts, fmt.Sprintf("%d surrogate key(s)", n))
	}
	if target.Soft {
		parts = append(parts, "soft")
	}
	return strings.Join(parts, ", ")
}
