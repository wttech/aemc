package cm

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestVariableValidate(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		variable Variable
		problem  string
	}{
		{Variable{Name: "API_HOST", Value: "x"}, ""},
		{Variable{Name: "_A", Value: "x"}, ""},
		{Variable{Name: "A", Value: "x"}, "2 to 100 characters"},
		{Variable{Name: strings.Repeat("A", 101), Value: "x"}, "2 to 100 characters"},
		{Variable{Name: "1A", Value: "x"}, "must not begin with a digit"},
		{Variable{Name: "API-HOST", Value: "x"}, "only letters"},
		{Variable{Name: "API_HOST", Value: "x", Type: "number"}, "must be 'string' or 'secretString'"},
		{Variable{Name: "API_HOST"}, "no value"},
		{Variable{Name: "API_HOST", Value: strings.Repeat("x", 2048)}, ""},
		{Variable{Name: "API_HOST", Value: strings.Repeat("x", 2049)}, "at most 2048"},
		{Variable{Name: "API_HOST", Value: strings.Repeat("x", 499), Type: VariableSecret}, ""},
		{Variable{Name: "API_HOST", Value: strings.Repeat("x", 500), Type: VariableSecret}, "shorter than 500"},
	} {
		err := tc.variable.validate()
		if tc.problem == "" {
			assert.NoError(t, err, tc.variable.Name)
		} else {
			assert.ErrorContains(t, err, tc.problem)
		}
	}
}

func TestRedactSecretValues(t *testing.T) {
	t.Parallel()
	body := `[{"name":"A_HOST","value":"example.com","type":"string"},{"name":"A_TOKEN","value":"s3cret","type":"secretString"},{"name":"B_TOKEN","value":"","type":"secretString"}]`
	redacted := RedactSecretValues(body)
	assert.NotContains(t, redacted, "s3cret")
	assert.Contains(t, redacted, `"value":"<redacted>"`)
	assert.Contains(t, redacted, "example.com", "plain values stay readable")
	assert.Contains(t, redacted, `"value":""`, "a deletion stays visible")
	assert.Equal(t, `{"phases":[]}`, RedactSecretValues(`{"phases":[]}`))
	assert.Equal(t, "secretString in text", RedactSecretValues("secretString in text"))
}

func TestVariableText(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "variable 'API_HOST', service publish, value 'api.example.com', status ready",
		Variable{Name: "API_HOST", Value: "api.example.com", Service: "publish", Status: "ready"}.MarshalText())
	assert.Equal(t, "variable 'API_TOKEN', secret, status ready",
		Variable{Name: "API_TOKEN", Type: VariableSecret, Status: "ready"}.MarshalText(), "a secret has no value to show")
}
