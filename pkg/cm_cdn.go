package pkg

import (
	"context"
	"fmt"
	"strings"

	"github.com/samber/lo"
	"github.com/wttech/aemc/pkg/cdn"
)

// CDN tiers that take purges, as their hosts name them.
var cdnTiers = []string{"publish", "preview"}

// CDNPurger purges with the Cloud Manager API's timeouts and retries.
func (m *CloudManager) CDNPurger() *cdn.Purger {
	cv := m.aem.config.Values()
	return cdn.New(cdn.Options{
		Timeout:      cv.GetDuration("cm.api.timeout"),
		Retries:      cv.GetInt("cm.api.retries"),
		RetryWait:    cv.GetDuration("cm.api.retry_wait"),
		RetryMaxWait: cv.GetDuration("cm.api.retry_max_wait"),
		Debug:        cv.GetBool("cm.api.debug"),
	})
}

// CDNPurgeKey is the configured purge key, 'cm.cdn.purge.key'; empty when none is set.
func (m *CloudManager) CDNPurgeKey() string {
	return m.aem.config.Values().GetString("cm.cdn.purge.key")
}

// CDNURL is the address of a tier of the environment named or identified by ref in a program, after 'cm.cdn.url'.
func (m *CloudManager) CDNURL(ctx context.Context, programRef, ref, tier string) (string, error) {
	if !lo.Contains(cdnTiers, tier) {
		return "", fmt.Errorf("tier '%s' is unknown; use one of: %s", tier, strings.Join(cdnTiers, ", "))
	}
	_, environment, err := m.FindEnvironment(ctx, programRef, ref)
	if err != nil {
		return "", err
	}
	return strings.NewReplacer("{tier}", tier, "{program}", environment.ProgramID, "{environment}", environment.ID).
		Replace(m.aem.config.Values().GetString("cm.cdn.url")), nil
}
