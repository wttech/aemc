package cfg

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSectionEnvVars(t *testing.T) {
	vars := SectionEnvVars([]string{"cm.pipeline.default", "cm.program.default", "log.level"})

	assert.Equal(t, []SectionEnvVar{
		{Name: "AEM_CM", Section: "cm", Key: "cm.pipeline.default"},
		{Name: "AEM_CM_PIPELINE", Section: "cm.pipeline", Key: "cm.pipeline.default"},
		{Name: "AEM_CM_PROGRAM", Section: "cm.program", Key: "cm.program.default"},
		{Name: "AEM_LOG", Section: "log", Key: "log.level"},
	}, vars)
}

// Tracked config files and docs never suggest a variable that would hide a section of keys.
func TestTemplatesUseNoSectionEnvVar(t *testing.T) {
	keys := append(defaultValues().AllKeys(), readTemplate(t, instanceTemplateFile, true).AllKeys()...)
	sections := map[string]string{}
	for _, v := range SectionEnvVars(keys) {
		sections[v.Name] = v.Section
	}

	files, err := filepath.Glob("../project/*/aem/default/etc/aem.yml")
	require.NoError(t, err)
	docs, err := filepath.Glob("../../docs/*.md")
	require.NoError(t, err)
	files = append(append(files, "../../aem/default/etc/aem.yml", "../../README.md"), docs...)
	// a variable read in '${...}', or set as in 'NAME: value', 'NAME=value' or 'export NAME'
	variable := regexp.MustCompile(`(?m)\$\{(AEM_[A-Z0-9_]+)|^\s*(?:export\s+)?(AEM_[A-Z0-9_]+)\s*[:=]`)
	for _, file := range files {
		content, err := os.ReadFile(file)
		require.NoError(t, err)
		for _, match := range variable.FindAllStringSubmatch(string(content), -1) {
			name := match[1] + match[2]
			section, hides := sections[name]
			assert.False(t, hides, "'%s' uses variable '%s', which hides every key under '%s'", file, name, section)
		}
	}
}
