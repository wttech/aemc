package pkg

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/ims"
	"github.com/wttech/aemc/pkg/instance"
	"golang.org/x/oauth2"
)

// IMSManager issues Adobe IMS access tokens for instance credentials and caches them per credential for the whole run,
// because instances are rebuilt on every lookup and must not each fetch a token.
type IMSManager struct {
	aem *AEM

	Timeout time.Duration

	mu      sync.Mutex
	sources map[string]*ims.CachedSource
}

func NewIMSManager(aem *AEM) *IMSManager {
	cv := aem.config.Values()

	return &IMSManager{
		aem:     aem,
		Timeout: cv.GetDuration("ims.http.timeout"),
		sources: map[string]*ims.CachedSource{},
	}
}

// TokenSource returns the shared token source for bearer or IMS credentials.
func (m *IMSManager) TokenSource(credentials instance.Credentials) (*ims.CachedSource, error) {
	key, err := credentialsKey(credentials)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if source, ok := m.sources[key]; ok {
		return source, nil
	}
	data, err := m.credentialsData(credentials)
	if err != nil {
		return nil, err
	}
	source, err := m.newSource(credentials.Type(), data)
	if err != nil {
		return nil, err
	}
	m.sources[key] = source
	return source, nil
}

// Source returns the shared token source cached under the key, building it on first use.
// The key must identify the credential without holding its secret (see credentialsKey).
func (m *IMSManager) Source(key string, refreshable bool, build func(client *http.Client) (oauth2.TokenSource, error)) (*ims.CachedSource, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if source, ok := m.sources[key]; ok {
		return source, nil
	}
	source, err := build(m.httpClient())
	if err != nil {
		return nil, err
	}
	cached := ims.NewCachedSource(source, refreshable)
	m.sources[key] = cached
	return cached, nil
}

func (m *IMSManager) newSource(credentialsType instance.CredentialsType, data []byte) (*ims.CachedSource, error) {
	switch credentialsType {
	case instance.CredentialsBearer:
		token, err := ims.ParseAccessToken(data)
		if err != nil {
			return nil, err
		}
		return ims.NewCachedSource(oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token}), false), nil
	case instance.CredentialsIMS:
		source, kind, err := ims.NewServiceTokenSource(data, m.httpClient())
		if err != nil {
			return nil, err
		}
		log.Debugf("using IMS technical account credentials (%s)", kind)
		return ims.NewCachedSource(source, true), nil
	default:
		return nil, fmt.Errorf("credentials of type '%s' do not use access tokens", credentialsType)
	}
}

func (m *IMSManager) credentialsData(credentials instance.Credentials) ([]byte, error) {
	switch c := credentials.(type) {
	case instance.BearerCredentials:
		if c.File != "" {
			return readCredentialsFile(c.File)
		}
		return []byte(c.Token), nil
	case instance.IMSCredentials:
		if c.File != "" {
			return readCredentialsFile(c.File)
		}
		return []byte(c.JSON), nil
	default:
		return nil, fmt.Errorf("credentials of type '%s' do not use access tokens", credentials.Type())
	}
}

// httpClient talks to IMS with TLS always verified, independent of 'instance.http.ignore_ssl_errors'.
func (m *IMSManager) httpClient() *http.Client {
	return &http.Client{Timeout: m.Timeout}
}

func readCredentialsFile(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read credentials file '%s': %w", path, err)
	}
	return data, nil
}

// credentialsKey identifies a credential without reading its file, so requests do not touch the disk once a token is cached.
// An inline secret is hashed, so it is not kept in memory as a map key.
func credentialsKey(credentials instance.Credentials) (string, error) {
	prefix := string(credentials.Type()) + ":"
	switch c := credentials.(type) {
	case instance.BearerCredentials:
		if c.File != "" {
			return prefix + "file:" + c.File, nil
		}
		return prefix + hashed(c.Token), nil
	case instance.IMSCredentials:
		if c.File != "" {
			return prefix + "file:" + c.File, nil
		}
		return prefix + hashed(c.JSON), nil
	default:
		return "", fmt.Errorf("credentials of type '%s' do not use access tokens", credentials.Type())
	}
}

func hashed(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
