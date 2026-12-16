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
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/wttech/aemc/pkg/common/httpx"
)

// Client calls the AEM Developer Console API of one environment.
type Client struct {
	// BaseURL is the author URL followed by the API base path, e.g. https://author-p1-e2.adobeaemcloud.com/adobe/experimental/devconsole-expires-20261015/devconsole.
	BaseURL string
	// HTTP authorizes requests with an Adobe IMS access token.
	HTTP *http.Client
	// States judge the states the API reports.
	States States
	// InProgressReasons are parts of a refusal telling that the same action already runs (Adobe behavior devconsole-action-in-progress).
	InProgressReasons []string
}

// ErrInProgress tells that an action was refused as the same one already runs, e.g. a hibernation repeated before the release shows it.
var ErrInProgress = errors.New("the same action is already in progress")

// States are the configured state sets of a release and its tiers, so a state Adobe adds is judged by configuration, not by code.
type States struct {
	ReleaseRunning    []string
	ReleaseHibernated []string
	TierRunning       []string
	TierStarting      []string
	TierStopped       []string
	TierUpdating      []string // running, but not on every replica
}

// Release is the state of an environment's AEM release, as the AEM Developer Console shows it.
type Release struct {
	State      string          `json:"releaseState"`
	Type       string          `json:"releaseType"`
	Replicas   int             `json:"replicas"`
	Available  int             `json:"available"`
	LastUpdate string          `json:"lastUpdate"`
	Tiers      map[string]Tier `json:"tiers"`
	states     States
}

// Tier is one tier of a release: author, publish or preview.
type Tier struct {
	Enabled   bool   `json:"enabled"`
	Desired   int    `json:"desired"`
	Available int    `json:"available"`
	State     string `json:"state"`
	states    States
}

// Phases of a tier as AEM Compose derives them from its state, the same way the AEM Developer Console does.
const (
	TierRunning    = "running"
	TierHibernated = "hibernated"
	TierStarting   = "starting"
	TierDegraded   = "degraded"
	TierUnknown    = "unknown" // a state no configured set names; never taken as running
)

// Phase derives the tier state the same way the AEM Developer Console does; the release turns running only after
// every tier runs (Adobe behavior devconsole-release-state).
func (t Tier) Phase() string {
	switch {
	case !t.Enabled || slices.Contains(t.states.TierStopped, t.State):
		return TierHibernated
	case slices.Contains(t.states.TierStarting, t.State):
		return TierStarting
	case slices.Contains(t.states.TierUpdating, t.State) || t.Available == 0:
		return TierDegraded
	case slices.Contains(t.states.TierRunning, t.State):
		return TierRunning
	default:
		return TierUnknown
	}
}

// Running tells whether the tier serves requests.
func (t Tier) Running() bool {
	return t.Phase() == TierRunning
}

// Running tells whether the whole release runs, every tier included.
func (r Release) Running() bool {
	return slices.Contains(r.states.ReleaseRunning, r.State)
}

// Hibernated tells whether the whole environment sleeps.
func (r Release) Hibernated() bool {
	return slices.Contains(r.states.ReleaseHibernated, r.State)
}

// Hibernating tells whether the environment is on its way to sleep: the release still reads running while the author has stopped.
func (r Release) Hibernating() bool {
	author, ok := r.Tiers["author"]
	return r.Running() && ok && author.Phase() == TierHibernated
}

// TierRunning tells whether the named tier serves requests; an unknown tier is not running.
func (r Release) TierRunning(name string) bool {
	tier, ok := r.Tiers[name]
	return ok && tier.Running()
}

// UnknownTierStates names the tiers whose state no configured set names, e.g. 'author: idle'.
func (r Release) UnknownTierStates() []string {
	var unknown []string
	for _, name := range slices.Sorted(maps.Keys(r.Tiers)) {
		if tier := r.Tiers[name]; tier.Enabled && tier.Phase() == TierUnknown {
			unknown = append(unknown, name+": "+tier.State)
		}
	}
	return unknown
}

// Status reads the release state.
func (c *Client) Status(ctx context.Context) (*Release, error) {
	var response struct {
		Status Release `json:"status"`
	}
	if err := c.call(ctx, http.MethodGet, "/releases/status", &response); err != nil {
		return nil, err
	}
	release := response.Status
	release.states = c.States
	for name, tier := range release.Tiers {
		tier.states = c.States
		release.Tiers[name] = tier
	}
	return &release, nil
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
		for _, reason := range c.InProgressReasons {
			if reason != "" && strings.Contains(response.Message, reason) {
				return fmt.Errorf("AEM Developer Console API refused '%s': %w", path, ErrInProgress)
			}
		}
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
		return fmt.Errorf("AEM Developer Console API answered '%s' with an unexpected body; Adobe may have changed or moved the API (%s): %w", r.path, movedHint, err)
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
	case e.StatusCode == http.StatusNotFound && slices.Contains(fixedPaths, e.Path):
		// the path names no resource that may be missing, so the API itself is not where it was (Adobe behavior devconsole-path)
		return message + "; Adobe may have moved the API (" + movedHint + ")"
	default:
		return message + "; check the environment in the AEM Developer Console"
	}
}

// fixedPaths are the paths of the API that name no resource of their own, so a 404 there tells the API is gone.
var fixedPaths = []string{
	"/releases/status", "/releases/hibernate", "/releases/dehibernate",
	"/rde-updates", "/rde-updates/artifacts", "/rde-runtime/restart", "/rde-runtime/reset",
}

// movedHint says where the API's address is set.
const movedHint = "its base path is 'instance.cloud.devconsole.path'; see Adobe's 'aio aem rde' plugin for the current one"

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

// guarded is the client following redirects only within the API's origin: its transport adds the credentials to every request.
func (c *Client) guarded() *http.Client {
	client := *c.HTTP
	client.CheckRedirect = httpx.RedirectWithin(c.BaseURL)
	return &client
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
	response, err := c.guarded().Do(request)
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
