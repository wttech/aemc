package ims

import (
	"encoding/json"
	"fmt"
	"strings"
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
