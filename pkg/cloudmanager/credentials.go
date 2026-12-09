package cloudmanager

import (
	"fmt"

	"github.com/wttech/aemc/pkg/common/unionx"
)

// CredentialsType discriminates the Cloud Manager credentials union under 'cloudmanager.credentials.type'.
type CredentialsType string

const (
	// CredentialsOAuth is an OAuth Server-to-Server credential of an Adobe Developer Console project with the Cloud Manager API.
	CredentialsOAuth CredentialsType = "oauth"
	// CredentialsBearer is a static access token, e.g. a user token from 'aio login', with the user's own Cloud Manager roles.
	CredentialsBearer CredentialsType = "bearer"
)

func CredentialsTypes() []string {
	return []string{string(CredentialsOAuth), string(CredentialsBearer)}
}

// Credentials is one of OAuthCredentials or BearerCredentials.
type Credentials interface {
	Type() CredentialsType
	// Headers are the API key (the client ID) and the IMS organization every request carries.
	Headers() (apiKey string, orgID string)
	validate() error
}

// OAuthCredentials are the values of an OAuth Server-to-Server credential in the Adobe Developer Console.
type OAuthCredentials struct {
	ClientID     string   `mapstructure:"client_id"`
	ClientSecret string   `mapstructure:"client_secret"`
	OrgID        string   `mapstructure:"org_id"`
	Scopes       []string `mapstructure:"scopes"`
}

func (c OAuthCredentials) Type() CredentialsType { return CredentialsOAuth }

func (c OAuthCredentials) Headers() (string, string) { return c.ClientID, c.OrgID }

func (c OAuthCredentials) validate() error {
	return required(map[string]string{"client_id": c.ClientID, "client_secret": c.ClientSecret, "org_id": c.OrgID})
}

// BearerCredentials hold a static access token, given inline or as a file, with the client ID it was issued to.
type BearerCredentials struct {
	Token    string `mapstructure:"token"`
	File     string `mapstructure:"file"`
	ClientID string `mapstructure:"client_id"`
	OrgID    string `mapstructure:"org_id"`
}

func (c BearerCredentials) Type() CredentialsType { return CredentialsBearer }

func (c BearerCredentials) Headers() (string, string) { return c.ClientID, c.OrgID }

func (c BearerCredentials) validate() error {
	if err := unionx.ExactlyOne(map[string]string{"token": c.Token, "file": c.File}); err != nil {
		return err
	}
	return required(map[string]string{"client_id": c.ClientID, "org_id": c.OrgID})
}

// ParseCredentials decodes the credentials union: 'type' selects the variant, any other unknown key is an error.
func ParseCredentials(settings map[string]any) (Credentials, error) {
	typeValue, fields := unionx.Split(settings)
	var result Credentials
	var err error
	switch CredentialsType(typeValue) {
	case CredentialsOAuth:
		result, err = decodeCredentials[OAuthCredentials](fields)
	case CredentialsBearer:
		result, err = decodeCredentials[BearerCredentials](fields)
	default:
		return nil, fmt.Errorf("Cloud Manager %w", unionx.TypeError(CredentialsTypes()))
	}
	if err != nil {
		return nil, fmt.Errorf("Cloud Manager credentials of type '%s': %w", typeValue, err)
	}
	return result, nil
}

func decodeCredentials[T Credentials](fields map[string]any) (Credentials, error) {
	result, err := unionx.Decode[T](fields)
	if err != nil {
		return nil, err
	}
	if err := result.validate(); err != nil {
		return nil, err
	}
	return result, nil
}

func required(values map[string]string) error {
	for _, key := range []string{"client_id", "client_secret", "org_id"} {
		if value, ok := values[key]; ok && value == "" {
			return fmt.Errorf("'%s' is required", key)
		}
	}
	return nil
}
