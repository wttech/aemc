// Package cdn purges the cache of the CDN in front of AEM as a Cloud Service, as Adobe documents it:
// a PURGE request to a domain of the service, authorized by a purge key configured in the project's 'cdn.yaml'.
package cdn

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/wttech/aemc/pkg/common/httpx"
)

// Headers of a purge request.
const (
	headerKey          = "X-AEM-Purge-Key"
	headerMode         = "X-AEM-Purge"
	headerSurrogateKey = "Surrogate-Key"
	modeSoft           = "soft"
	modeAll            = "all"
)

// Target says what to purge: paths, surrogate keys, or everything; soft marks content stale instead of removing it.
type Target struct {
	Paths         []string
	SurrogateKeys []string
	All           bool
	Soft          bool
}

// Validate refuses an empty or a contradictory target.
func (t Target) Validate() error {
	switch {
	case t.All && (len(t.Paths) > 0 || len(t.SurrogateKeys) > 0):
		return fmt.Errorf("purging everything leaves no room for paths or surrogate keys")
	case t.All && t.Soft:
		return fmt.Errorf("purging everything is always hard; a soft purge takes paths or surrogate keys")
	case !t.All && len(t.Paths) == 0 && len(t.SurrogateKeys) == 0:
		return fmt.Errorf("name what to purge: paths, surrogate keys, or everything")
	}
	for _, path := range t.Paths {
		if !strings.HasPrefix(path, "/") {
			return fmt.Errorf("path '%s' must begin with '/'", path)
		}
	}
	return nil
}

// Purged is one purge request done.
type Purged struct {
	URL           string `json:"url" yaml:"url"`
	SurrogateKeys string `json:"surrogate_keys,omitempty" yaml:"surrogate_keys,omitempty"`
	Mode          string `json:"mode" yaml:"mode"` // hard, soft or all
	Status        int    `json:"status" yaml:"status"`
}

// MarshalText is one line per purge in text output; JSON and YAML carry every field.
func (p Purged) MarshalText() string {
	if p.SurrogateKeys != "" {
		return fmt.Sprintf("surrogate keys '%s' at '%s', mode %s, status %d", p.SurrogateKeys, p.URL, p.Mode, p.Status)
	}
	return fmt.Sprintf("'%s', mode %s, status %d", p.URL, p.Mode, p.Status)
}

// Options configure the purger.
type Options struct {
	Timeout      time.Duration
	Retries      int
	RetryWait    time.Duration
	RetryMaxWait time.Duration
	Debug        bool
}

// Purger sends purge requests. It carries only the purge key: no Cloud Manager credential ever goes to a CDN domain.
type Purger struct {
	rest *resty.Client
}

func New(opts Options) *Purger {
	rest := resty.New().
		SetTimeout(opts.Timeout).
		SetDebug(opts.Debug).
		SetDisableWarn(true).
		SetRetryCount(opts.Retries).
		SetRetryWaitTime(opts.RetryWait).
		SetRetryMaxWaitTime(opts.RetryMaxWait).
		SetRetryAfter(func(_ *resty.Client, response *resty.Response) (time.Duration, error) {
			wait, _ := httpx.RetryAfter(response.Header().Get("Retry-After"))
			return wait, nil
		}).
		AddRetryCondition(transient).
		SetRedirectPolicy(resty.NoRedirectPolicy()). // the key goes to the named domain only
		OnRequestLog(func(log *resty.RequestLog) error {
			if log.Header.Get(headerKey) != "" {
				log.Header.Set(headerKey, "<redacted>")
			}
			return nil
		})
	return &Purger{rest: rest}
}

// transient repeats a purge that failed in passing; a purge is idempotent.
func transient(response *resty.Response, err error) bool {
	if err != nil {
		return true
	}
	status := response.StatusCode()
	return status == http.StatusTooManyRequests || status >= http.StatusInternalServerError
}

// Purge purges a target on the domain at baseURL, e.g. 'https://publish-p1-e2.adobeaemcloud.com': one request per path,
// one for all surrogate keys, or one for everything. It stops at the first refusal and returns what was purged before.
func (p *Purger) Purge(ctx context.Context, baseURL, key string, target Target) ([]Purged, error) {
	if err := target.Validate(); err != nil {
		return nil, err
	}
	if key == "" {
		return nil, fmt.Errorf("no purge key given")
	}
	baseURL = strings.TrimSuffix(baseURL, "/")
	mode := "hard"
	switch {
	case target.All:
		mode = modeAll
	case target.Soft:
		mode = modeSoft
	}
	var done []Purged
	for _, path := range target.Paths {
		purged, err := p.send(ctx, Purged{URL: baseURL + path, Mode: mode}, key)
		if err != nil {
			return done, err
		}
		done = append(done, purged)
	}
	if len(target.SurrogateKeys) > 0 || target.All {
		purged, err := p.send(ctx, Purged{URL: baseURL + "/", SurrogateKeys: strings.Join(target.SurrogateKeys, " "), Mode: mode}, key)
		if err != nil {
			return done, err
		}
		done = append(done, purged)
	}
	return done, nil
}

func (p *Purger) send(ctx context.Context, purge Purged, key string) (Purged, error) {
	request := p.rest.R().SetContext(ctx).SetHeader(headerKey, key)
	if purge.Mode != "hard" {
		request.SetHeader(headerMode, purge.Mode)
	}
	if purge.SurrogateKeys != "" {
		request.SetHeader(headerSurrogateKey, purge.SurrogateKeys)
	}
	response, err := request.Execute("PURGE", purge.URL)
	if err != nil {
		return purge, fmt.Errorf("cannot purge '%s': %w", purge.URL, err)
	}
	purge.Status = response.StatusCode()
	switch {
	case purge.Status == http.StatusUnauthorized || purge.Status == http.StatusForbidden:
		return purge, &RefusedError{Purged: purge, Body: strings.TrimSpace(response.String())}
	case response.IsError() || purge.Status >= http.StatusMultipleChoices:
		return purge, fmt.Errorf("cannot purge '%s': %s: %s", purge.URL, response.Status(), strings.TrimSpace(response.String()))
	}
	return purge, nil
}

// RefusedError tells that the CDN did not take the purge key.
type RefusedError struct {
	Purged Purged
	Body   string
}

func (e *RefusedError) Error() string {
	return fmt.Sprintf("purge of '%s' refused (%d): the purge key is wrong, or the domain has no purge rule in the 'cdn.yaml' deployed by a config pipeline; %s", e.Purged.URL, e.Purged.Status, e.Body)
}
