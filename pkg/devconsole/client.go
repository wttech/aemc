// Package devconsole is the client of the AEM Developer Console API served on the author host of an AEM as a Cloud Service environment.
// The API is undocumented: Adobe's AEM Developer Console and RDE plugin use it, and Adobe changes it on its own schedule.
// It is the only place in AEM Compose that knows its paths and payloads.
package devconsole

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Client calls the AEM Developer Console API of one environment.
type Client struct {
	// BaseURL is the author URL followed by the API base path, e.g. https://author-p1-e2.adobeaemcloud.com/adobe/experimental/devconsole-expires-20261015/devconsole.
	BaseURL string
	// HTTP authorizes requests with an Adobe IMS access token.
	HTTP *http.Client
}

// Release is the state of an environment's AEM release, as the AEM Developer Console shows it.
type Release struct {
	State      string          `json:"releaseState"`
	Type       string          `json:"releaseType"`
	Replicas   int             `json:"replicas"`
	Available  int             `json:"available"`
	LastUpdate string          `json:"lastUpdate"`
	Tiers      map[string]Tier `json:"tiers"`
}

// Release states reported by the API.
const (
	ReleaseRunning    = "running"
	ReleaseHibernated = "hibernated"
	ReleaseStarting   = "starting"
)

// Tier is one tier of a release: author, publish or preview.
type Tier struct {
	Enabled   bool   `json:"enabled"`
	Desired   int    `json:"desired"`
	Available int    `json:"available"`
	State     string `json:"state"`
}

// Tier states as the AEM Developer Console derives them.
const (
	TierRunning    = "running"
	TierHibernated = "hibernated"
	TierStarting   = "starting"
	TierDegraded   = "degraded"
)

// Phase derives the tier state the same way the AEM Developer Console does; the release turns running only after
// every tier runs (Adobe behavior devconsole-release-state).
func (t Tier) Phase() string {
	switch {
	case !t.Enabled || t.State == "stopped":
		return TierHibernated
	case t.State == "starting":
		return TierStarting
	case t.State == "updating" || t.Available == 0:
		return TierDegraded
	default:
		return TierRunning
	}
}

// Running tells whether the tier serves requests.
func (t Tier) Running() bool {
	return t.Phase() == TierRunning
}

// Hibernated tells whether the whole environment sleeps.
func (r Release) Hibernated() bool {
	return r.State == ReleaseHibernated
}

// Hibernating tells whether the environment is on its way to sleep: the release still reads running while the author has stopped.
func (r Release) Hibernating() bool {
	author, ok := r.Tiers["author"]
	return r.State == ReleaseRunning && ok && author.Phase() == TierHibernated
}

// TierRunning tells whether the named tier serves requests; an unknown tier is not running.
func (r Release) TierRunning(name string) bool {
	tier, ok := r.Tiers[name]
	return ok && tier.Running()
}

// Status reads the release state.
func (c *Client) Status(ctx context.Context) (*Release, error) {
	var response struct {
		Status Release `json:"status"`
	}
	if err := c.call(ctx, http.MethodGet, "/releases/status", &response); err != nil {
		return nil, err
	}
	return &response.Status, nil
}

// Hibernate starts putting the environment to sleep; it returns before the environment sleeps.
func (c *Client) Hibernate(ctx context.Context) error {
	return c.act(ctx, "/releases/hibernate")
}

// Dehibernate starts waking the environment; it returns before the environment runs.
func (c *Client) Dehibernate(ctx context.Context) error {
	return c.act(ctx, "/releases/dehibernate")
}

func (c *Client) act(ctx context.Context, path string) error {
	var response struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}
	if err := c.call(ctx, http.MethodPost, path, &response); err != nil {
		return err
	}
	if !response.OK {
		return fmt.Errorf("AEM Developer Console API refused '%s': %s", path, response.Message)
	}
	return nil
}

func (c *Client) call(ctx context.Context, method, path string, result any) error {
	var body any
	if method == http.MethodPost {
		body = struct{}{}
	}
	reply, err := c.exchange(ctx, method, path, body)
	if err != nil {
		return err
	}
	return reply.decode(result)
}

// reply is an answer of the API with a success status.
type reply struct {
	path   string
	status int
	header http.Header
	body   []byte
}

func (r reply) decode(result any) error {
	if err := json.Unmarshal(r.body, result); err != nil {
		return fmt.Errorf("AEM Developer Console API answered '%s' with an unexpected body; Adobe may have changed it: %w", r.path, err)
	}
	return nil
}

// APIError is an answer of the API with a status other than success.
type APIError struct {
	Path       string
	StatusCode int
	Status     string
	Body       string // short text the API gives as the reason, e.g. 'Deployment in progress'
}

func (e *APIError) Error() string {
	message := fmt.Sprintf("AEM Developer Console API answered '%s' with %s", e.Path, e.Status)
	detail := e.detail()
	if detail != "" && detail != http.StatusText(e.StatusCode) && len(detail) <= 200 && !strings.HasPrefix(detail, "<") {
		message += ": " + detail
	}
	switch {
	case e.StatusCode == http.StatusForbidden && strings.Contains(detail, "not allowlisted"):
		// Adobe behavior rde-runtime-allowlist
		return message + "; list the credential's client ID under 'allowedClientIDs' in a configuration of kind 'API' and deploy it with the config pipeline, on an RDE with 'aem cloudmanager rde install <directory>'"
	case e.StatusCode == http.StatusForbidden:
		return message + "; the credentials have no access to the environment's AEM Developer Console"
	default:
		return message + "; check the environment in the AEM Developer Console"
	}
}

// detail is the reason the answer gives: the 'detail' of a problem document (RFC 9457), else the whole body.
func (e *APIError) detail() string {
	var problem struct {
		Detail string `json:"detail"`
	}
	if json.Unmarshal([]byte(e.Body), &problem) == nil && problem.Detail != "" {
		return problem.Detail
	}
	return strings.TrimSpace(e.Body)
}

// HasStatus tells whether err is an answer of the API with the given status code.
func HasStatus(err error, code int) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == code
}

// exchange sends body, when not nil, as JSON and reads the whole answer; a status other than 2xx is an *APIError.
func (c *Client) exchange(ctx context.Context, method, path string, body any) (*reply, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(c.BaseURL, "/")+path, reader)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	if reader != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.HTTP.Do(request)
	if err != nil {
		return nil, fmt.Errorf("cannot call AEM Developer Console API '%s': %w", path, err)
	}
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, fmt.Errorf("cannot read AEM Developer Console API response of '%s': %w", path, err)
	}
	if response.StatusCode/100 != 2 {
		return nil, &APIError{Path: path, StatusCode: response.StatusCode, Status: response.Status, Body: string(data)}
	}
	return &reply{path: path, status: response.StatusCode, header: response.Header, body: data}, nil
}
