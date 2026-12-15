package cfg

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/samber/lo"
	"github.com/spf13/cast"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Project templates list every option with its default commented out ('#key: value'), so a default changed in a release
// reaches existing projects; only what a project decides itself is set: instances and values differing from the default,
// such as references to environment variables. README.md shows the instance template as the reference of all options.
const (
	instanceTemplateFile = "../project/instance/aem/default/etc/aem.yml"
	readmeFile           = "../../README.md"
)

// templateFiles are the project templates: true for those listing every option; the one of classic AEM leaves out
// the options of AEM as a Cloud Service and Cloud Manager.
var templateFiles = map[string]bool{
	instanceTemplateFile:                             true,
	"../project/app_cloud/aem/default/etc/aem.yml":   true,
	"../project/app_classic/aem/default/etc/aem.yml": false,
}

// devProjectFile is the configuration of the development project in this repository, a copy of the instance template.
const devProjectFile = "../../aem/default/etc/aem.yml"

// Instance definitions are data, not options with defaults.
var templateDataKeyPrefixes = []string{"instance.config."}

// Options whose default is detected at runtime, so a value in the template would override the detection.
var templateRuntimeKeys = []string{"output.no_color"}

// optionComment is an option commented out: '#' right before the key or list item, at the line's indentation;
// a comment describing an option starts with '# '.
var optionComment = regexp.MustCompile(`(?m)^(\s*)#(\S)`)

func TestTemplatesListEveryDefault(t *testing.T) {
	defaults := defaultValues()
	for file, complete := range templateFiles {
		if !complete {
			continue
		}
		options := readTemplate(t, file, true)
		for _, key := range defaults.AllKeys() {
			if slices.Contains(templateRuntimeKeys, key) {
				continue
			}
			assert.True(t, options.IsSet(key), "option '%s' has a default but is missing in '%s'", key, file)
		}
	}
}

func TestTemplatesHaveNoUnknownOption(t *testing.T) {
	defaults := defaultValues()
	for file := range templateFiles {
		for _, key := range readTemplate(t, file, true).AllKeys() {
			if hasAnyPrefix(key, templateDataKeyPrefixes) {
				continue
			}
			assert.True(t, defaultKnown(defaults, key), "option '%s' in '%s' has no default, so the code does not read it", key, file)
		}
	}
}

func TestTemplatesCommentOutDefaults(t *testing.T) {
	defaults := defaultValues()
	for file := range templateFiles {
		active := readTemplate(t, file, false)
		options := readTemplate(t, file, true)
		for _, key := range lo.Uniq(lo.FilterMap(options.AllKeys(), func(key string, _ int) (string, bool) { return optionKey(defaults, key) })) {
			if active.IsSet(key) {
				value := active.Get(key)
				assert.False(t, sameValue(defaults.Get(key), value),
					"option '%s' in '%s' is set to its default; comment it out, so a default changed in a release reaches projects", key, file)
				continue
			}
			value := options.Get(key)
			assert.True(t, sameValue(defaults.Get(key), value), "option '%s' in '%s' is commented out with '%v', not with its default '%v'", key, file, value, defaults.Get(key))
		}
	}
}

// optionKey is the option a template key belongs to: the key itself, or the map option it is an entry of
// (e.g. 'vendor.java.download.replacements'); false for instance definitions and keys without a default.
func optionKey(defaults *viper.Viper, key string) (string, bool) {
	if hasAnyPrefix(key, templateDataKeyPrefixes) {
		return "", false
	}
	for parent := key; strings.Contains(parent, "."); {
		parent = parent[:strings.LastIndex(parent, ".")]
		if mapOption(defaults.Get(parent)) {
			return parent, true
		}
	}
	return key, defaults.IsSet(key)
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

func TestDevProjectUsesInstanceTemplate(t *testing.T) {
	template, err := os.ReadFile(instanceTemplateFile)
	require.NoError(t, err)
	dev, err := os.ReadFile(devProjectFile)
	require.NoError(t, err)
	assert.Equal(t, string(template), string(dev), "copy '%s' to '%s'", instanceTemplateFile, devProjectFile)
}

func defaultValues() *viper.Viper {
	c := new(Config)
	c.setDefaults()
	return c.viper
}

// readTemplate reads a template as a project does, or with every option uncommented.
func readTemplate(t *testing.T, file string, uncommented bool) *viper.Viper {
	content, err := os.ReadFile(file)
	require.NoError(t, err)
	if uncommented {
		content = optionComment.ReplaceAll(content, []byte("$1$2"))
	}
	result := viper.New()
	result.SetConfigType("yml")
	require.NoError(t, result.ReadConfig(bytes.NewReader(content)), "'%s' is not valid YAML", file)
	return result
}

// sameValue compares a template value with a default, read as the default's type, e.g. '10m' as a duration.
func sameValue(defaultValue, value any) bool {
	switch expected := defaultValue.(type) {
	case time.Duration:
		return cast.ToDuration(value) == expected
	case bool:
		return cast.ToBool(value) == expected
	case int:
		return cast.ToInt(value) == expected
	case string:
		return cast.ToString(value) == expected
	case []string:
		return slices.Equal(cast.ToStringSlice(value), expected)
	}
	expected, _ := json.Marshal(defaultValue)
	actual, _ := json.Marshal(value)
	return string(expected) == string(actual)
}

// mapOption tells a default that is a map of its own, e.g. map[string]string, from a section viper reads as map[string]any.
func mapOption(value any) bool {
	_, section := value.(map[string]any)
	return reflect.ValueOf(value).Kind() == reflect.Map && !section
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
