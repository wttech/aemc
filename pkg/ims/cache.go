package ims

import (
	"sync"

	"golang.org/x/oauth2"
)

// CachedSource reuses a token until shortly before it expires and drops it when the server rejects it.
// Unlike oauth2.ReuseTokenSource it can be invalidated, so a revoked token is replaced on the next request.
type CachedSource struct {
	mu          sync.Mutex
	source      oauth2.TokenSource
	token       *oauth2.Token
	refreshable bool
}

// NewCachedSource wraps a source; refreshable tells whether the source can issue a new token (a static token cannot).
func NewCachedSource(source oauth2.TokenSource, refreshable bool) *CachedSource {
	return &CachedSource{source: source, refreshable: refreshable}
}

func (c *CachedSource) Token() (*oauth2.Token, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token.Valid() {
		return c.token, nil
	}
	token, err := c.source.Token()
	if err != nil {
		return nil, err
	}
	c.token = token
	return token, nil
}

// Refreshable tells whether invalidating the token lets the source issue a new one.
func (c *CachedSource) Refreshable() bool {
	return c.refreshable
}

// Invalidate drops the cached token so the next call fetches a new one.
func (c *CachedSource) Invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.token = nil
}
