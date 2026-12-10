// Package cix presents console output the way a CI service renders it: colors, error annotations and collapsible
// sections written as the service's own log markers. It changes how output looks, never what a command does.
package cix

import (
	"fmt"
	"strings"
)

// Platform is a CI service whose log markers are written.
type Platform string

const (
	// Auto detects the platform from the environment variables the CI service sets.
	Auto      Platform = "auto"
	GitHub    Platform = "github"
	GitLab    Platform = "gitlab"
	Azure     Platform = "azure"
	TeamCity  Platform = "teamcity"
	Buildkite Platform = "buildkite"
	// None writes no markers.
	None Platform = "none"
)

// Getenv reads an environment variable; os.Getenv in production, a map in tests.
type Getenv func(key string) string

// detections are the variables each service documents as set in every job, checked in this order.
var detections = []struct {
	platform Platform
	detected func(Getenv) bool
}{
	{GitHub, func(env Getenv) bool { return isTrue(env("GITHUB_ACTIONS")) }},
	{GitLab, func(env Getenv) bool { return isTrue(env("GITLAB_CI")) }},
	{Azure, func(env Getenv) bool { return isTrue(env("TF_BUILD")) }},
	{TeamCity, func(env Getenv) bool { return env("TEAMCITY_VERSION") != "" }},
	{Buildkite, func(env Getenv) bool { return isTrue(env("BUILDKITE")) }},
}

// Platforms lists the values accepted by Resolve.
func Platforms() []string {
	result := []string{string(Auto)}
	for _, d := range detections {
		result = append(result, string(d.platform))
	}
	return append(result, string(None))
}

// Detect is the CI service the process runs in, or None.
func Detect(env Getenv) Platform {
	for _, d := range detections {
		if d.detected(env) {
			return d.platform
		}
	}
	return None
}

// Resolve turns a configured value into a platform, detecting it for Auto.
func Resolve(value string, env Getenv) (Platform, error) {
	platform := Platform(strings.ToLower(strings.TrimSpace(value)))
	switch {
	case platform == Auto:
		return Detect(env), nil
	case platform == None:
		return None, nil
	}
	for _, d := range detections {
		if d.platform == platform {
			return platform, nil
		}
	}
	return None, fmt.Errorf("unsupported CI platform '%s'; supported ones are: %s", value, strings.Join(Platforms(), ", "))
}

func isTrue(value string) bool {
	return strings.EqualFold(value, "true")
}
