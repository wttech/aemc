package ims

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseAccessToken(t *testing.T) {
	t.Parallel()

	token, err := ParseAccessToken([]byte(`{"ok":true,"statusCode":200,"accessToken":"abc"}`))
	assert.NoError(t, err)
	assert.Equal(t, "abc", token)

	token, err = ParseAccessToken([]byte(" abc\n"))
	assert.NoError(t, err)
	assert.Equal(t, "abc", token)

	_, err = ParseAccessToken([]byte(`{"ok":true}`))
	assert.ErrorContains(t, err, "lacks 'accessToken'")

	_, err = ParseAccessToken([]byte("  "))
	assert.ErrorContains(t, err, "empty")
}

func TestTokenUserID(t *testing.T) {
	t.Parallel()

	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": "ABC@techacct.adobe.com"}).SignedString([]byte("k"))
	require.NoError(t, err)
	userID, err := TokenUserID(token)
	require.NoError(t, err)
	assert.Equal(t, "ABC@techacct.adobe.com", userID)

	token, err = jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": "x"}).SignedString([]byte("k"))
	require.NoError(t, err)
	_, err = TokenUserID(token)
	assert.ErrorContains(t, err, "no 'user_id' claim")

	_, err = TokenUserID("not-a-jwt")
	assert.Error(t, err)
}

func TestExpiresInMillis(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 24*time.Hour, ExpiresInMillis(86_400_000))
}

func TestServiceTokenSourceOAuthServerToServer(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/ims/token/v3", r.URL.Path)
		assert.NoError(t, r.ParseForm())
		assert.Equal(t, "client_credentials", r.PostForm.Get("grant_type"))
		assert.Equal(t, "cid", r.PostForm.Get("client_id"))
		assert.Equal(t, "secret", r.PostForm.Get("client_secret"))
		assert.Equal(t, "openid AdobeID", r.PostForm.Get("scope"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"s2s-token","token_type":"bearer","expires_in":86399}`))
	}))
	defer server.Close()

	data, _ := json.Marshal(map[string]any{
		"imsEndpoint":      server.URL,
		"scopes":           []string{"openid", "AdobeID"},
		"technicalAccount": map[string]string{"clientId": "cid", "clientSecret": "secret"},
	})
	source, kind, err := NewServiceTokenSource(data, server.Client())
	require.NoError(t, err)
	assert.Equal(t, KindOAuthServerToServer, kind)

	token, err := source.Token()
	require.NoError(t, err)
	assert.Equal(t, "s2s-token", token.AccessToken)
	assert.WithinDuration(t, time.Now().Add(86399*time.Second), token.Expiry, time.Minute)
}

func TestServiceTokenSourceJWT(t *testing.T) {
	t.Parallel()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/ims/exchange/jwt", r.URL.Path)
		assert.NoError(t, r.ParseForm())
		assert.Equal(t, "cid", r.PostForm.Get("client_id"))
		claims := jwt.MapClaims{}
		_, err := jwt.ParseWithClaims(r.PostForm.Get("jwt_token"), claims, func(*jwt.Token) (any, error) { return &key.PublicKey, nil })
		assert.NoError(t, err)
		assert.Equal(t, "org@AdobeOrg", claims["iss"])
		assert.Equal(t, "tech@techacct.adobe.com", claims["sub"])
		assert.Equal(t, "http://"+r.Host+"/c/cid", claims["aud"])
		assert.Equal(t, true, claims["http://"+r.Host+"/s/ent_aem_cloud_api"])
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"jwt-token","token_type":"bearer","expires_in":86399000}`))
	}))
	defer server.Close()

	data, _ := json.Marshal(map[string]any{
		"ok": true,
		"integration": map[string]any{
			"imsEndpoint":      server.URL,
			"metascopes":       "ent_aem_cloud_api",
			"technicalAccount": map[string]string{"clientId": "cid", "clientSecret": "secret"},
			"id":               "tech@techacct.adobe.com",
			"org":              "org@AdobeOrg",
			"privateKey":       string(keyPEM),
		},
	})
	source, kind, err := NewServiceTokenSource(data, server.Client())
	require.NoError(t, err)
	assert.Equal(t, KindJWT, kind)

	token, err := source.Token()
	require.NoError(t, err)
	assert.Equal(t, "jwt-token", token.AccessToken)
	assert.WithinDuration(t, time.Now().Add(86399*time.Second), token.Expiry, time.Minute)
}

func TestServiceTokenSourceIncomplete(t *testing.T) {
	t.Parallel()

	_, _, err := NewServiceTokenSource([]byte(`{"imsEndpoint":"ims-na1.adobelogin.com"}`), http.DefaultClient)
	assert.ErrorContains(t, err, "lacks 'technicalAccount.clientId', 'technicalAccount.clientSecret'")
}
