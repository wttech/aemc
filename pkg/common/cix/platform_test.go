package cix

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func envOf(vars map[string]string) Getenv {
	return func(key string) string { return vars[key] }
}

func TestDetect(t *testing.T) {
	cases := []struct {
		vars     map[string]string
		expected Platform
	}{
		{map[string]string{}, None},
		{map[string]string{"GITHUB_ACTIONS": "true"}, GitHub},
		{map[string]string{"GITLAB_CI": "true"}, GitLab},
		{map[string]string{"TF_BUILD": "True"}, Azure},
		{map[string]string{"TEAMCITY_VERSION": "2025.07"}, TeamCity},
		{map[string]string{"BUILDKITE": "true"}, Buildkite},
		{map[string]string{"GITHUB_ACTIONS": "false"}, None},
		{map[string]string{"CI": "true"}, None},
	}
	for _, c := range cases {
		assert.Equal(t, c.expected, Detect(envOf(c.vars)), "%v", c.vars)
	}
}

func TestResolve(t *testing.T) {
	github := envOf(map[string]string{"GITHUB_ACTIONS": "true"})

	platform, err := Resolve("auto", github)
	assert.NoError(t, err)
	assert.Equal(t, GitHub, platform)

	platform, err = Resolve("none", github)
	assert.NoError(t, err)
	assert.Equal(t, None, platform)

	platform, err = Resolve("GitLab", github)
	assert.NoError(t, err)
	assert.Equal(t, GitLab, platform)

	_, err = Resolve("jenkins", github)
	assert.ErrorContains(t, err, "auto, github, gitlab, azure, teamcity, buildkite, none")
}

func TestColorDisabled(t *testing.T) {
	cases := []struct {
		vars     map[string]string
		terminal bool
		expected bool
	}{
		{map[string]string{}, true, false},
		{map[string]string{}, false, true},
		{map[string]string{"NO_COLOR": "1"}, true, true},
		{map[string]string{"NO_COLOR": "1", "FORCE_COLOR": "1", "GITHUB_ACTIONS": "true"}, false, true},
		{map[string]string{"FORCE_COLOR": "1"}, false, false},
		{map[string]string{"GITLAB_CI": "true"}, false, false},
		{map[string]string{"TERM": "dumb"}, true, true},
		{map[string]string{"CI": "true"}, false, true},
	}
	for _, c := range cases {
		assert.Equal(t, c.expected, ColorDisabled(envOf(c.vars), c.terminal), "%v terminal=%v", c.vars, c.terminal)
	}
}
