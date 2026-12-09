package cfg

import (
	"os"
	"sort"
	"strings"

	log "github.com/sirupsen/logrus"
)

var envKeyReplacer = strings.NewReplacer(".", "_")

// EnvVar names the environment variable that sets a config key, e.g. 'AEM_CM_PIPELINE_DEFAULT' for 'cm.pipeline.default'.
func EnvVar(key string) string {
	return EnvPrefix + "_" + strings.ToUpper(envKeyReplacer.Replace(key))
}

// SectionEnvVar is an environment variable named after a section of config keys.
// Viper reads such a variable before the keys under the section, so when it is set, none of those keys is read.
type SectionEnvVar struct {
	Name    string
	Section string
	Key     string // a key under the section, to name the variable to use instead
}

// SectionEnvVars lists the environment variables named after a section of the given keys, e.g. 'AEM_CM_PIPELINE' for 'cm.pipeline'.
func SectionEnvVars(keys []string) []SectionEnvVar {
	sorted := append([]string(nil), keys...)
	sort.Strings(sorted)
	seen := map[string]bool{}
	var result []SectionEnvVar
	for _, key := range sorted {
		parts := strings.Split(key, ".")
		for i := 1; i < len(parts); i++ {
			section := strings.Join(parts[:i], ".")
			if seen[section] {
				continue
			}
			seen[section] = true
			result = append(result, SectionEnvVar{Name: EnvVar(section), Section: section, Key: key})
		}
	}
	return result
}

// warnSectionEnvVars reports set environment variables that hide a whole section of keys, a trap that otherwise shows only as missing values.
func (c *Config) warnSectionEnvVars() {
	for _, v := range SectionEnvVars(c.viper.AllKeys()) {
		if _, set := os.LookupEnv(v.Name); set {
			log.Warnf("environment variable '%s' hides every AEM config key under '%s', so none of them is read; unset it and set a key's own variable instead, e.g. '%s'", v.Name, v.Section, EnvVar(v.Key))
		}
	}
}
