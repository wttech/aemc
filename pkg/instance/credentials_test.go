package instance

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseCredentials(t *testing.T) {
	t.Parallel()

	basic, err := ParseCredentials(map[string]any{"type": "basic", "user": "admin", "password": "secret"})
	assert.NoError(t, err)
	assert.Equal(t, BasicCredentials{User: "admin", Password: "secret"}, basic)

	bearer, err := ParseCredentials(map[string]any{"type": "bearer", "token": "", "file": "token.json"})
	assert.NoError(t, err)
	assert.Equal(t, BearerCredentials{File: "token.json"}, bearer)

	ims, err := ParseCredentials(map[string]any{"type": "ims", "file": "", "json": `{"imsEndpoint":"x"}`})
	assert.NoError(t, err)
	assert.Equal(t, IMSCredentials{JSON: `{"imsEndpoint":"x"}`}, ims)
}

func TestParseCredentialsInvalid(t *testing.T) {
	t.Parallel()

	_, err := ParseCredentials(map[string]any{"user": "admin"})
	assert.ErrorContains(t, err, "'type' must be one of: basic, bearer, ims")

	_, err = ParseCredentials(map[string]any{"type": "basic", "user": "admin", "pasword": "typo"})
	assert.ErrorContains(t, err, "pasword")

	_, err = ParseCredentials(map[string]any{"type": "basic", "user": "admin"})
	assert.ErrorContains(t, err, "'user' and 'password' are required")

	_, err = ParseCredentials(map[string]any{"type": "bearer", "token": "a", "file": "b"})
	assert.ErrorContains(t, err, "exactly one of 'file' or 'token' must be set")

	_, err = ParseCredentials(map[string]any{"type": "ims", "file": "", "json": ""})
	assert.ErrorContains(t, err, "exactly one of 'file' or 'json' must be set")
}
