package ims

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/oauth2"
)

// jwtAssertionLifetime bounds the signed assertion only; the access token IMS returns lives much longer.
const jwtAssertionLifetime = 10 * time.Minute

// jwtSource exchanges a signed JWT for an access token (legacy AEM service credentials).
// Adobe deprecated JWT credentials without an end date; this source is removed when Adobe ends them.
type jwtSource struct {
	ctx         context.Context
	client      *http.Client
	integration jwtIntegration
	key         *rsa.PrivateKey
}

func newJWTSource(ctx context.Context, integration jwtIntegration, client *http.Client) (oauth2.TokenSource, error) {
	if err := requireFields(map[string]string{
		"integration.imsEndpoint":                   integration.IMSEndpoint,
		"integration.metascopes":                    integration.Metascopes,
		"integration.technicalAccount.clientId":     integration.TechnicalAccount.ClientID,
		"integration.technicalAccount.clientSecret": integration.TechnicalAccount.ClientSecret,
		"integration.id":                            integration.ID,
		"integration.org":                           integration.Org,
		"integration.privateKey":                    integration.PrivateKey,
	}); err != nil {
		return nil, err
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(integration.PrivateKey))
	if err != nil {
		return nil, fmt.Errorf("cannot parse 'integration.privateKey': %w", err)
	}
	return &jwtSource{ctx: ctx, client: client, integration: integration, key: key}, nil
}

func (s *jwtSource) Token() (*oauth2.Token, error) {
	assertion, err := s.assertion(time.Now())
	if err != nil {
		return nil, err
	}
	form := url.Values{
		"client_id":     {s.integration.TechnicalAccount.ClientID},
		"client_secret": {s.integration.TechnicalAccount.ClientSecret},
		"jwt_token":     {assertion},
	}
	request, err := http.NewRequestWithContext(s.ctx, http.MethodPost, endpointURL(s.integration.IMSEndpoint, "/ims/exchange/jwt"), strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := s.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("cannot exchange JWT for an access token: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	var body struct {
		AccessToken      string `json:"access_token"`
		TokenType        string `json:"token_type"`
		ExpiresIn        int64  `json:"expires_in"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("cannot exchange JWT for an access token: unreadable response (%s): %w", response.Status, err)
	}
	if response.StatusCode != http.StatusOK || body.AccessToken == "" {
		return nil, fmt.Errorf("cannot exchange JWT for an access token: %s", imsErrorText(response.Status, body.Error, body.ErrorDescription))
	}
	return &oauth2.Token{
		AccessToken: body.AccessToken,
		TokenType:   body.TokenType,
		// the JWT exchange reports 'expires_in' in milliseconds, unlike OAuth Server-to-Server
		Expiry: time.Now().Add(ExpiresInMillis(body.ExpiresIn)),
	}, nil
}

func (s *jwtSource) assertion(now time.Time) (string, error) {
	claims := jwt.MapClaims{
		"exp": now.Add(jwtAssertionLifetime).Unix(),
		"iss": s.integration.Org,
		"sub": s.integration.ID,
		"aud": endpointURL(s.integration.IMSEndpoint, "/c/"+s.integration.TechnicalAccount.ClientID),
	}
	for _, metascope := range strings.Split(s.integration.Metascopes, ",") {
		if metascope = strings.TrimSpace(metascope); metascope != "" {
			claims[endpointURL(s.integration.IMSEndpoint, "/s/"+metascope)] = true
		}
	}
	return jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(s.key)
}

// ExpiresInMillis converts the JWT exchange's 'expires_in', which IMS reports in milliseconds.
func ExpiresInMillis(value int64) time.Duration {
	return time.Duration(value) * time.Millisecond
}

func imsErrorText(status string, code string, description string) string {
	switch {
	case description != "":
		return fmt.Sprintf("%s (%s)", description, status)
	case code != "":
		return fmt.Sprintf("%s (%s)", code, status)
	default:
		return status
	}
}
