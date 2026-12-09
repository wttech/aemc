// Package unionx decodes a configuration union discriminated by a 'type' key (the OpenAPI discriminator pattern).
package unionx

import (
	"fmt"
	"slices"
	"strings"

	"github.com/go-viper/mapstructure/v2"
)

// TypeKey is the discriminator of a union.
const TypeKey = "type"

// Split separates the discriminator from the variant's fields.
func Split(settings map[string]any) (string, map[string]any) {
	typeValue, _ := settings[TypeKey].(string)
	fields := map[string]any{}
	for k, v := range settings {
		if k != TypeKey {
			fields[k] = v
		}
	}
	return typeValue, fields
}

// Decode decodes the fields of one variant strictly: an unknown key is an error.
func Decode[T any](fields map[string]any) (T, error) {
	var result T
	decoder, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{Result: &result, ErrorUnused: true})
	if err != nil {
		return result, err
	}
	err = decoder.Decode(fields)
	return result, err
}

// ExactlyOne requires exactly one of alternative values to be set.
func ExactlyOne(values map[string]string) error {
	var keys, set []string
	for k, v := range values {
		keys = append(keys, "'"+k+"'")
		if v != "" {
			set = append(set, k)
		}
	}
	if len(set) == 1 {
		return nil
	}
	slices.Sort(keys)
	return fmt.Errorf("exactly one of %s must be set", strings.Join(keys, " or "))
}

// TypeError tells which discriminator values are accepted.
func TypeError(types []string) error {
	return fmt.Errorf("credentials '%s' must be one of: %s", TypeKey, strings.Join(types, ", "))
}
