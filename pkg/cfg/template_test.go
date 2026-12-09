package cfg

import (
	"bytes"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The instance project template lists every configuration option, and README.md shows it as the reference.
const (
	instanceTemplateFile = "../project/instance/aem/default/etc/aem.yml"
	readmeFile           = "../../README.md"
)

// Instance definitions are data, not options with defaults.
var templateDataKeyPrefixes = []string{"instance.config."}

// Options whose default is detected at runtime, so a value in the template would override the detection.
var templateRuntimeKeys = []string{"output.no_color"}

func TestInstanceTemplateListsEveryDefault(t *testing.T) {
	c := new(Config)
	c.setDefaults()
	template := readInstanceTemplate(t)

	for _, key := range c.viper.AllKeys() {
		if slices.Contains(templateRuntimeKeys, key) {
			continue
		}
		assert.True(t, template.IsSet(key), "option '%s' has a default but is missing in '%s'", key, instanceTemplateFile)
	}
}

func TestInstanceTemplateHasNoUnknownOption(t *testing.T) {
	c := new(Config)
	c.setDefaults()
	template := readInstanceTemplate(t)

	for _, key := range template.AllKeys() {
		if hasAnyPrefix(key, templateDataKeyPrefixes) {
			continue
		}
		assert.True(t, defaultKnown(c.viper, key), "option '%s' in '%s' has no default, so the code does not read it", key, instanceTemplateFile)
	}
}

func TestReadmeShowsInstanceTemplate(t *testing.T) {
	template, err := os.ReadFile(instanceTemplateFile)
	require.NoError(t, err)
	readme, err := os.ReadFile(readmeFile)
	require.NoError(t, err)

	block := regexp.MustCompile("(?s)Below are listed all available configuration options[^\n]*\n\n```shell\n(.*?)```\n").FindSubmatch(readme)
	require.NotNil(t, block, "configuration options block not found in '%s'", readmeFile)
	assert.Equal(t, string(template), string(block[1]), "copy '%s' into the configuration options block of '%s'", instanceTemplateFile, readmeFile)
}

func readInstanceTemplate(t *testing.T) *viper.Viper {
	content, err := os.ReadFile(instanceTemplateFile)
	require.NoError(t, err)
	result := viper.New()
	result.SetConfigType("yml")
	require.NoError(t, result.ReadConfig(bytes.NewReader(content)))
	return result
}

// defaultKnown tells if a key has a default, either itself or as an entry of a map option (e.g. 'vendor.java.download.replacements').
func defaultKnown(defaults *viper.Viper, key string) bool {
	if defaults.IsSet(key) {
		return true
	}
	for parent := key; strings.Contains(parent, "."); {
		parent = parent[:strings.LastIndex(parent, ".")]
		if reflect.ValueOf(defaults.Get(parent)).Kind() == reflect.Map {
			return true
		}
	}
	return false
}

func hasAnyPrefix(value string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}
