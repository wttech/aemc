// Package ims obtains Adobe IMS access tokens for AEM as a Cloud Service from the credentials the AEM Developer Console hands out.
package ims

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
)

// serviceCredentials covers both technical account JSON shapes of the AEM Developer Console:
// OAuth Server-to-Server (fields at the top level) and legacy JWT (fields under 'integration', with a private key).
type serviceCredentials struct {
	IMSEndpoint      string           `json:"imsEndpoint"`
	Scopes           []string         `json:"scopes"`
	TechnicalAccount technicalAccount `json:"technicalAccount"`
	ID               string           `json:"id"`
	Org              string           `json:"org"`

	Integration *jwtIntegration `json:"integration"`
}

type technicalAccount struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
}

type jwtIntegration struct {
	IMSEndpoint      string           `json:"imsEndpoint"`
	Metascopes       string           `json:"metascopes"`
	TechnicalAccount technicalAccount `json:"technicalAccount"`
	ID               string           `json:"id"`
	Org              string           `json:"org"`
	PrivateKey       string           `json:"privateKey"`
}

// Kind names the credential flavour detected from the JSON, for messages.
type Kind string

const (
	KindOAuthServerToServer Kind = "OAuth Server-to-Server"
	KindJWT                 Kind = "JWT (legacy)"
)

// NewServiceTokenSource reads a technical account JSON from the AEM Developer Console and returns a token source for it.
// The HTTP client is used for calls to IMS; the returned source fetches a new token on every call, so callers cache it.
func NewServiceTokenSource(data []byte, client *http.Client) (oauth2.TokenSource, Kind, error) {
	var creds serviceCredentials
	if err := json.Unmarshal(data, &creds); err != nil {
		return nil, "", fmt.Errorf("cannot parse technical account JSON: %w", err)
	}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, client)
	if creds.Integration != nil {
		source, err := newJWTSource(ctx, *creds.Integration, client)
		return source, KindJWT, err
	}
	if err := requireFields(map[string]string{
		"imsEndpoint":                   creds.IMSEndpoint,
		"technicalAccount.clientId":     creds.TechnicalAccount.ClientID,
		"technicalAccount.clientSecret": creds.TechnicalAccount.ClientSecret,
	}); err != nil {
		return nil, KindOAuthServerToServer, err
	}
	return NewClientCredentialsSource(client, creds.IMSEndpoint, creds.TechnicalAccount.ClientID, creds.TechnicalAccount.ClientSecret, creds.Scopes), KindOAuthServerToServer, nil
}

// NewClientCredentialsSource is an OAuth Server-to-Server token source (the client credentials grant at IMS).
// The returned source fetches a new token on every call, so callers cache it.
func NewClientCredentialsSource(client *http.Client, endpoint, clientID, clientSecret string, scopes []string) oauth2.TokenSource {
	config := clientcredentials.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		TokenURL:     endpointURL(endpoint, "/ims/token/v3"),
		Scopes:       scopes,
		AuthStyle:    oauth2.AuthStyleInParams,
	}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, client)
	return &clientCredentialsSource{ctx: ctx, config: config}
}

// clientCredentialsSource fetches a new token on every call; config.TokenSource would cache it internally,
// out of reach of CachedSource.Invalidate.
type clientCredentialsSource struct {
	ctx    context.Context
	config clientcredentials.Config
}

func (s *clientCredentialsSource) Token() (*oauth2.Token, error) {
	return s.config.Token(s.ctx)
}

// endpointURL accepts the IMS endpoint as the JSON gives it, a bare host, or with a scheme.
func endpointURL(endpoint string, path string) string {
	endpoint = strings.TrimSuffix(endpoint, "/")
	if !strings.Contains(endpoint, "://") {
		endpoint = "https://" + endpoint
	}
	return endpoint + path
}

func requireFields(fields map[string]string) error {
	var missing []string
	for name, value := range fields {
		if value == "" {
			missing = append(missing, "'"+name+"'")
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return fmt.Errorf("technical account JSON lacks %s", strings.Join(missing, ", "))
	}
	return nil
}
