package instance

import (
	"fmt"

	"github.com/wttech/aemc/pkg/common/unionx"
)

// CredentialsType discriminates the instance credentials union under 'instance.config.<id>.credentials.type'.
type CredentialsType string

const (
	// CredentialsBasic is a user and password, sent as HTTP Basic authentication.
	CredentialsBasic CredentialsType = "basic"
	// CredentialsBearer is a static access token, e.g. a Local Development Token from the AEM Developer Console.
	CredentialsBearer CredentialsType = "bearer"
	// CredentialsIMS is an AEM technical account JSON from the AEM Developer Console (OAuth Server-to-Server or legacy JWT).
	CredentialsIMS CredentialsType = "ims"
)

func CredentialsTypes() []string {
	return []string{string(CredentialsBasic), string(CredentialsBearer), string(CredentialsIMS)}
}

// Credentials is one of BasicCredentials, BearerCredentials or IMSCredentials.
type Credentials interface {
	Type() CredentialsType
	validate() error
}

type BasicCredentials struct {
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
}

func (c BasicCredentials) Type() CredentialsType { return CredentialsBasic }

func (c BasicCredentials) validate() error {
	if c.User == "" || c.Password == "" {
		return fmt.Errorf("'user' and 'password' are required")
	}
	return nil
}

// BearerCredentials holds a static access token, given inline or as a file.
// The file holds the token itself or the Local Development Token JSON downloaded from the AEM Developer Console.
type BearerCredentials struct {
	Token string `mapstructure:"token"`
	File  string `mapstructure:"file"`
}

func (c BearerCredentials) Type() CredentialsType { return CredentialsBearer }

func (c BearerCredentials) validate() error {
	return unionx.ExactlyOne(map[string]string{"token": c.Token, "file": c.File})
}

// IMSCredentials holds the technical account JSON from the AEM Developer Console, given as a file or as content.
type IMSCredentials struct {
	File string `mapstructure:"file"`
	JSON string `mapstructure:"json"`
}

func (c IMSCredentials) Type() CredentialsType { return CredentialsIMS }

func (c IMSCredentials) validate() error {
	return unionx.ExactlyOne(map[string]string{"file": c.File, "json": c.JSON})
}

// ParseCredentials decodes the credentials union: 'type' selects the variant, any other unknown key is an error.
func ParseCredentials(settings map[string]any) (Credentials, error) {
	typeValue, fields := unionx.Split(settings)
	var result Credentials
	var err error
	switch CredentialsType(typeValue) {
	case CredentialsBasic:
		result, err = decodeCredentials[BasicCredentials](fields)
	case CredentialsBearer:
		result, err = decodeCredentials[BearerCredentials](fields)
	case CredentialsIMS:
		result, err = decodeCredentials[IMSCredentials](fields)
	default:
		return nil, unionx.TypeError(CredentialsTypes())
	}
	if err != nil {
		return nil, fmt.Errorf("credentials of type '%s': %w", typeValue, err)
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
