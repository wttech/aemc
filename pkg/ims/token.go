package ims

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

// ParseAccessToken reads a static access token: either the token itself or the Local Development Token JSON
// downloaded from the AEM Developer Console, which holds it under 'accessToken'.
func ParseAccessToken(data []byte) (string, error) {
	text := strings.TrimSpace(string(data))
	if strings.HasPrefix(text, "{") {
		var body struct {
			AccessToken string `json:"accessToken"`
		}
		if err := json.Unmarshal([]byte(text), &body); err != nil {
			return "", fmt.Errorf("cannot parse access token JSON: %w", err)
		}
		if body.AccessToken == "" {
			return "", fmt.Errorf("access token JSON lacks 'accessToken'")
		}
		return body.AccessToken, nil
	}
	if text == "" {
		return "", fmt.Errorf("access token is empty")
	}
	return text, nil
}

// TokenUserID reads the 'user_id' claim of an IMS access token, e.g. '<id>@techacct.adobe.com' for a technical account,
// so a client can recognize what it did itself. The token is not verified: it is the client's own, just obtained from IMS.
func TokenUserID(accessToken string) (string, error) {
	claims := jwt.MapClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(accessToken, claims); err != nil {
		return "", fmt.Errorf("cannot read access token claims: %w", err)
	}
	userID, _ := claims["user_id"].(string)
	if userID == "" {
		return "", fmt.Errorf("access token has no 'user_id' claim")
	}
	return userID, nil
}
