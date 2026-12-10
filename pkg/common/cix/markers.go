package cix

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/wttech/aemc/pkg/common"
)

// markers writes a CI service's log markers; each line returned is written as one line of output.
type markers interface {
	// errorAnnotation marks a message as an error the service lists apart from the log; "" when it has no such marker.
	errorAnnotation(message string) string
	// section wraps lines into a section collapsed in the service's log view.
	section(title string, lines []string) []string
}

func newMarkers(platform Platform, now func() time.Time, token func() string) markers {
	switch platform {
	case GitHub:
		return githubMarkers{token: token}
	case GitLab:
		return gitlabMarkers{now: now}
	case Azure:
		return azureMarkers{}
	case TeamCity:
		return teamcityMarkers{}
	case Buildkite:
		return buildkiteMarkers{}
	default:
		return plainMarkers{}
	}
}

// plainMarkers is output without a CI service: the lines under their title.
type plainMarkers struct{}

func (plainMarkers) errorAnnotation(string) string { return "" }

func (plainMarkers) section(title string, lines []string) []string {
	return append([]string{title + ":"}, lines...)
}

// githubMarkers are workflow commands, see https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-commands.
// The lines of a section come from elsewhere (e.g. a build log), so command processing is stopped around them.
type githubMarkers struct {
	token func() string
}

var githubDataEscaper = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")

func (githubMarkers) errorAnnotation(message string) string {
	return "::error::" + githubDataEscaper.Replace(message)
}

func (m githubMarkers) section(title string, lines []string) []string {
	token := m.token()
	result := []string{"::group::" + githubDataEscaper.Replace(title), "::stop-commands::" + token}
	result = append(result, lines...)
	return append(result, "::"+token+"::", "::endgroup::")
}

// gitlabMarkers are collapsible sections, see https://docs.gitlab.com/ci/jobs/job_logs/#custom-collapsible-sections.
// GitLab has no error annotations in job logs.
type gitlabMarkers struct {
	now func() time.Time
}

func (gitlabMarkers) errorAnnotation(string) string { return "" }

func (m gitlabMarkers) section(title string, lines []string) []string {
	at := m.now()
	name := fmt.Sprintf("aem_%d", at.UnixNano())
	header := strings.NewReplacer("\r", " ", "\n", " ").Replace(title)
	result := []string{fmt.Sprintf("\x1b[0Ksection_start:%d:%s[collapsed=true]\r\x1b[0K%s", at.Unix(), name, header)}
	result = append(result, lines...)
	return append(result, fmt.Sprintf("\x1b[0Ksection_end:%d:%s\r\x1b[0K", m.now().Unix(), name))
}

// azureMarkers are logging commands, see https://learn.microsoft.com/en-us/azure/devops/pipelines/scripts/logging-commands.
type azureMarkers struct{}

var azureMessageEscaper = strings.NewReplacer("%", "%AZP25", "\r", "%0D", "\n", "%0A")

func (azureMarkers) errorAnnotation(message string) string {
	return "##vso[task.logissue type=error]" + azureMessageEscaper.Replace(message)
}

func (azureMarkers) section(title string, lines []string) []string {
	result := []string{"##[group]" + azureMessageEscaper.Replace(title)}
	result = append(result, lines...)
	return append(result, "##[endgroup]")
}

// teamcityMarkers are service messages, see https://www.jetbrains.com/help/teamcity/service-messages.html.
// An error is a message with status ERROR, not a build problem, so that it does not change the build status.
type teamcityMarkers struct{}

var teamcityValueEscaper = strings.NewReplacer("|", "||", "'", "|'", "\n", "|n", "\r", "|r", "[", "|[", "]", "|]")

func (teamcityMarkers) errorAnnotation(message string) string {
	return fmt.Sprintf("##teamcity[message text='%s' status='ERROR']", teamcityValueEscaper.Replace(message))
}

func (teamcityMarkers) section(title string, lines []string) []string {
	name := teamcityValueEscaper.Replace(title)
	result := []string{fmt.Sprintf("##teamcity[blockOpened name='%s']", name)}
	result = append(result, lines...)
	return append(result, fmt.Sprintf("##teamcity[blockClosed name='%s']", name))
}

// buildkiteMarkers are log groups, see https://buildkite.com/docs/pipelines/configure/managing-log-output.
// A group lasts until the next one starts, so an expanded group named after the tool follows the section.
// Buildkite has no error annotations in job logs.
type buildkiteMarkers struct{}

func (buildkiteMarkers) errorAnnotation(string) string { return "" }

func (buildkiteMarkers) section(title string, lines []string) []string {
	header := strings.NewReplacer("\r", " ", "\n", " ").Replace(title)
	result := []string{"--- " + header}
	result = append(result, lines...)
	return append(result, "+++ "+common.AppName)
}

var ansiEscape = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

// stripColors removes ANSI escape sequences, which an annotation shows literally.
func stripColors(text string) string {
	return ansiEscape.ReplaceAllString(text, "")
}
