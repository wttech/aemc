package cix

import (
	"bytes"
	"testing"
	"time"

	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testExcerpt = Excerpt{Title: "step 'build' log ends with", Lines: []string{"[ERROR] BUILD FAILURE", "::warning::from the build"}}

// format logs one entry through the formatter decorating a plain text formatter.
func format(platform Platform, level log.Level, message string, fields log.Fields) string {
	at := time.Unix(1700000000, 5)
	logger := log.New()
	out := new(bytes.Buffer)
	logger.SetOutput(out)
	logger.SetFormatter(newFormatter(&log.TextFormatter{DisableColors: true, DisableTimestamp: true}, platform,
		func() time.Time { return at }, func() string { return "t0k3n" }))
	logger.WithFields(fields).Log(level, message)
	return out.String()
}

func TestFormatterErrorAnnotation(t *testing.T) {
	cases := map[Platform]string{
		GitHub:    "level=error msg=\"100% done\\nnot\"\n::error::100%25 done%0Anot\n",
		GitLab:    "level=error msg=\"100% done\\nnot\"\n",
		Azure:     "level=error msg=\"100% done\\nnot\"\n##vso[task.logissue type=error]100%AZP25 done%0Anot\n",
		TeamCity:  "level=error msg=\"100% done\\nnot\"\n##teamcity[message text='100% done|nnot' status='ERROR']\n",
		Buildkite: "level=error msg=\"100% done\\nnot\"\n",
		None:      "level=error msg=\"100% done\\nnot\"\n",
	}
	for platform, expected := range cases {
		assert.Equal(t, expected, format(platform, log.ErrorLevel, "100% done\nnot", nil), "%s", platform)
	}
}

func TestFormatterAnnotatesOnlyErrors(t *testing.T) {
	assert.Equal(t, "level=warning msg=careful\n", format(GitHub, log.WarnLevel, "careful", nil))
}

func TestFormatterAnnotationWithoutColors(t *testing.T) {
	assert.Contains(t, format(GitHub, log.ErrorLevel, "\x1b[31mfailed\x1b[0m", nil), "\n::error::failed\n")
}

func TestFormatterExcerpt(t *testing.T) {
	cases := map[Platform]string{
		GitHub: "level=info msg=failed step=build\n" +
			"::group::step 'build' log ends with\n::stop-commands::t0k3n\n" +
			"[ERROR] BUILD FAILURE\n::warning::from the build\n" +
			"::t0k3n::\n::endgroup::\n",
		GitLab: "level=info msg=failed step=build\n" +
			"\x1b[0Ksection_start:1700000000:aem_1700000000000000005[collapsed=true]\r\x1b[0Kstep 'build' log ends with\n" +
			"[ERROR] BUILD FAILURE\n::warning::from the build\n" +
			"\x1b[0Ksection_end:1700000000:aem_1700000000000000005\r\x1b[0K\n",
		Azure: "level=info msg=failed step=build\n" +
			"##[group]step 'build' log ends with\n" +
			"[ERROR] BUILD FAILURE\n::warning::from the build\n" +
			"##[endgroup]\n",
		TeamCity: "level=info msg=failed step=build\n" +
			"##teamcity[blockOpened name='step |'build|' log ends with']\n" +
			"[ERROR] BUILD FAILURE\n::warning::from the build\n" +
			"##teamcity[blockClosed name='step |'build|' log ends with']\n",
		Buildkite: "level=info msg=failed step=build\n" +
			"--- step 'build' log ends with\n" +
			"[ERROR] BUILD FAILURE\n::warning::from the build\n" +
			"+++ AEM Compose\n",
		None: "level=info msg=failed step=build\n" +
			"step 'build' log ends with:\n" +
			"[ERROR] BUILD FAILURE\n::warning::from the build\n",
	}
	for platform, expected := range cases {
		actual := format(platform, log.InfoLevel, "failed", log.Fields{ExcerptField: testExcerpt, "step": "build"})
		assert.Equal(t, expected, actual, "%s", platform)
	}
}

func TestFormatterKeepsEntryFields(t *testing.T) {
	entry := log.WithField(ExcerptField, testExcerpt)
	_, err := newFormatter(&log.TextFormatter{}, GitHub, time.Now, randomToken).Format(entry)
	require.NoError(t, err)
	assert.Contains(t, entry.Data, ExcerptField)
}
