package pkg

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"github.com/wttech/aemc/pkg/devconsole"
	"github.com/wttech/aemc/pkg/instance"
)

// ReleaseUntilAll awaits the whole release, all tiers included; otherwise a tier name is awaited.
const ReleaseUntilAll = "all"

// cloudTiers are the tiers of an environment, as named by the AEM Developer Console API.
var cloudTiers = []string{string(instance.CloudServiceAuthor), string(instance.CloudServicePublish), string(instance.CloudServicePreview)}

// ReleaseUntilValues are the accepted values of awaiting a woken environment.
func ReleaseUntilValues() []string {
	return append(slices.Clone(cloudTiers), ReleaseUntilAll)
}

// CloudEnvironment is an AEM as a Cloud Service environment, reached through the AEM Developer Console API with the credentials of one of its instances.
// The API is undocumented (see pkg/devconsole), so nothing else depends on it: a failure here never fails an unrelated command.
type CloudEnvironment struct {
	instance Instance
	host     instance.CloudHost
}

// HibernatedError tells that a request reached an environment that sleeps.
type HibernatedError struct {
	Environment string
	Tier        string
	Phase       string // tier state, e.g. 'hibernated' or 'starting' while waking
}

func (e *HibernatedError) Error() string {
	if e.Phase != devconsole.TierHibernated {
		return fmt.Sprintf("AEM as a Cloud Service environment '%s' answers with its hibernation page, as its %s is %s; await it with 'aem instance dehibernate --await'", e.Environment, e.Tier, e.Phase)
	}
	return fmt.Sprintf("AEM as a Cloud Service environment '%s' is hibernated; wake it with 'aem instance dehibernate --await', or set 'instance.cloud.dehibernate.auto: true' to wake it on demand", e.Environment)
}

// CloudEnvironment is the environment the instance belongs to, known only for an Adobe-managed host.
func (i Instance) CloudEnvironment() (*CloudEnvironment, error) {
	host, ok := i.CloudHost()
	if !ok {
		return nil, fmt.Errorf("%s > the AEM as a Cloud Service environment is known only for an Adobe-managed host (author-p…-e….adobeaemcloud.com), not '%s'", i.IDColor(), i.http.Hostname())
	}
	return &CloudEnvironment{instance: i, host: host}, nil
}

// CloudEnvironments groups instances by environment, so each environment is acted on once.
// An author instance is preferred to reach the environment, as the API is served by the author.
func (im *InstanceManager) CloudEnvironments(instances []Instance) ([]CloudEnvironment, error) {
	var result []CloudEnvironment
	for _, i := range instances {
		environment, err := i.CloudEnvironment()
		if err != nil {
			return nil, err
		}
		index := lo.IndexOf(lo.Map(result, func(e CloudEnvironment, _ int) string { return e.Name() }), environment.Name())
		if index < 0 {
			result = append(result, *environment)
		} else if environment.host.Service == instance.CloudServiceAuthor {
			result[index] = *environment
		}
	}
	return result, nil
}

// Name identifies the environment as Adobe does in host names, e.g. 'p123-e456'.
func (e CloudEnvironment) Name() string {
	return e.host.Environment()
}

// Instances selects the given instances that belong to this environment.
func (e CloudEnvironment) Instances(instances []Instance) []Instance {
	return lo.Filter(instances, func(i Instance, _ int) bool {
		host, ok := i.CloudHost()
		return ok && host.Environment() == e.Name()
	})
}

func (e CloudEnvironment) client() *devconsole.Client {
	cv := e.instance.manager.aem.config.Values()
	return &devconsole.Client{
		BaseURL: e.host.AuthorURL() + cv.GetString("instance.cloud.devconsole.path"),
		HTTP: &http.Client{
			Transport: e.instance.HTTP().Transport(),
			Timeout:   cv.GetDuration("instance.cloud.devconsole.timeout"),
		},
		States:            devconsoleStates(cv),
		InProgressReasons: cv.GetStringSlice("instance.cloud.release.in_progress_reasons"),
	}
}

// devconsoleStates are the release and tier states of the AEM Developer Console API, after 'instance.cloud.release.*'.
func devconsoleStates(cv *viper.Viper) devconsole.States {
	return devconsole.States{
		ReleaseRunning:    cv.GetStringSlice("instance.cloud.release.state.running"),
		ReleaseHibernated: cv.GetStringSlice("instance.cloud.release.state.hibernated"),
		TierRunning:       cv.GetStringSlice("instance.cloud.release.tier.state.running"),
		TierStarting:      cv.GetStringSlice("instance.cloud.release.tier.state.starting"),
		TierStopped:       cv.GetStringSlice("instance.cloud.release.tier.state.stopped"),
		TierUpdating:      cv.GetStringSlice("instance.cloud.release.tier.state.updating"),
	}
}

// Release reads the state of the environment's release.
func (e CloudEnvironment) Release() (*devconsole.Release, error) {
	release, err := e.client().Status(context.Background())
	if err != nil {
		return nil, fmt.Errorf("environment '%s' > %w", e.Name(), err)
	}
	return release, nil
}

// Hibernate puts the environment to sleep unless it already sleeps or is on its way there.
func (e CloudEnvironment) Hibernate() (bool, error) {
	release, err := e.Release()
	if err != nil {
		return false, err
	}
	if release.Hibernated() {
		log.Infof("environment '%s' > already hibernated", e.Name())
		return false, nil
	}
	log.Infof("environment '%s' > hibernating", e.Name())
	if err := e.client().Hibernate(context.Background()); errors.Is(err, devconsole.ErrInProgress) {
		log.Infof("environment '%s' > already hibernating", e.Name())
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("environment '%s' > %w", e.Name(), err)
	}
	return true, nil
}

// Dehibernate wakes the environment unless it already runs or is starting.
func (e CloudEnvironment) Dehibernate() (bool, error) {
	release, err := e.Release()
	if err != nil {
		return false, err
	}
	if release.Hibernating() {
		log.Infof("environment '%s' > still hibernating, waking it once it sleeps", e.Name())
		if err := e.AwaitHibernated(); err != nil {
			return false, err
		}
	} else if !release.Hibernated() {
		log.Infof("environment '%s' > not hibernated (%s)", e.Name(), release.State)
		return false, nil
	}
	log.Infof("environment '%s' > dehibernating", e.Name())
	if err := e.client().Dehibernate(context.Background()); errors.Is(err, devconsole.ErrInProgress) {
		log.Infof("environment '%s' > already waking", e.Name())
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("environment '%s' > %w", e.Name(), err)
	}
	return true, nil
}

// AwaitHibernated waits until the whole environment sleeps.
func (e CloudEnvironment) AwaitHibernated() error {
	return e.await("hibernated", func(release devconsole.Release) bool { return release.Hibernated() })
}

// AwaitRunning waits until the given tier runs, or the whole release for 'all'.
func (e CloudEnvironment) AwaitRunning(until string) error {
	if !lo.Contains(ReleaseUntilValues(), until) {
		return fmt.Errorf("environment '%s' > cannot await '%s'; use one of: %s", e.Name(), until, strings.Join(ReleaseUntilValues(), ", "))
	}
	if until == ReleaseUntilAll {
		return e.await("running", func(release devconsole.Release) bool { return release.Running() })
	}
	if release, err := e.Release(); err == nil {
		if _, ok := release.Tiers[until]; !ok {
			return fmt.Errorf("environment '%s' > has no %s tier to await", e.Name(), until)
		}
	}
	return e.await(until+" running", func(release devconsole.Release) bool { return release.TierRunning(until) })
}

func (e CloudEnvironment) await(expected string, done func(devconsole.Release) bool) error {
	cv := e.instance.manager.aem.config.Values()
	interval := cv.GetDuration("instance.cloud.release.interval")
	timeout := cv.GetDuration("instance.cloud.release.timeout")
	started := time.Now()
	reported := ""
	warned := map[string]bool{}
	for {
		release, err := e.Release()
		if err != nil {
			log.Warn(err)
		} else {
			if done(*release) {
				log.Infof("environment '%s' > %s after %s", e.Name(), expected, time.Since(started).Round(time.Second))
				return nil
			}
			for _, unknown := range release.UnknownTierStates() {
				if !warned[unknown] {
					log.Warnf("environment '%s' > tier %s has a state no set names, so it is not taken as running; name it in 'instance.cloud.release.tier.state.*'", e.Name(), unknown)
					warned[unknown] = true
				}
			}
			if summary := releaseSummary(*release); summary != reported {
				log.Infof("environment '%s' > awaiting %s: %s", e.Name(), expected, summary)
				reported = summary
			}
		}
		if time.Since(started) > timeout {
			return fmt.Errorf("environment '%s' > not %s after %s ('instance.cloud.release.timeout')", e.Name(), expected, timeout)
		}
		time.Sleep(interval)
	}
}

func releaseSummary(release devconsole.Release) string {
	tiers := lo.Map(slices.Sorted(maps.Keys(release.Tiers)), func(name string, _ int) string {
		tier := release.Tiers[name]
		if phase := tier.Phase(); phase != devconsole.TierUnknown {
			return name + " " + phase
		}
		return fmt.Sprintf("%s '%s'", name, tier.State)
	})
	return fmt.Sprintf("release %s (%s)", release.State, strings.Join(tiers, ", "))
}

// tierPhase is the state of the instance's own tier, empty when it cannot be read: a probe failure never fails the caller.
func (e CloudEnvironment) tierPhase() string {
	release, err := e.Release()
	if err != nil {
		log.Debug(err)
		return ""
	}
	tier, ok := release.Tiers[string(e.host.Service)]
	if !ok {
		return ""
	}
	return tier.Phase()
}

// wake dehibernates the environment and waits until the instance's tier runs; used when 'instance.cloud.dehibernate.auto' is on.
func (e CloudEnvironment) wake() error {
	if _, err := e.Dehibernate(); err != nil {
		return err
	}
	return e.AwaitRunning(string(e.host.Service))
}

// sleeping confirms with the release state that the instance's tier does not run; it is asked only after a response looked like Adobe's hibernation page.
func (e CloudEnvironment) sleeping() (*HibernatedError, error) {
	release, err := e.Release()
	if err != nil {
		return nil, err
	}
	tier := string(e.host.Service)
	if release.TierRunning(tier) {
		return nil, nil
	}
	phase := devconsole.TierHibernated
	if t, ok := release.Tiers[tier]; ok {
		phase = t.Phase()
	}
	return &HibernatedError{Environment: e.Name(), Tier: tier, Phase: phase}, nil
}

// asHibernatedError finds a HibernatedError behind the wrapping of resty and net/http.
func asHibernatedError(err error) (*HibernatedError, bool) {
	var hibernated *HibernatedError
	ok := errors.As(err, &hibernated)
	return hibernated, ok
}
