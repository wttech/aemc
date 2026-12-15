// Package cloudmanager is the anti-corruption layer (Evans) over the Adobe Cloud Manager API:
// only this package knows its JSON, link relations and status strings. It follows HAL links from one entry URL, as Adobe's own SDK does,
// instead of building URLs. It takes its configuration through Options, so it does not depend on the facade.
package cm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
	"golang.org/x/oauth2"
)

// Options configure the client; values at risk of an Adobe change come from configuration.
type Options struct {
	// EntryURL is where navigation starts, the tenant list.
	EntryURL string
	// RelPrefix is the namespace of Adobe's link relations, e.g. 'http://ns.adobe.com/adobecloud/rel/'.
	RelPrefix string
	// Transport authorizes requests (access token, API key and IMS organization headers).
	Transport http.RoundTripper
	Timeout   time.Duration
	// Retries of idempotent requests on transient failures, with exponential backoff and jitter between RetryWait and RetryMaxWait.
	Retries      int
	RetryWait    time.Duration
	RetryMaxWait time.Duration
	Debug        bool
	// RequestLog and ResponseLog redact the debug log.
	RequestLog  resty.RequestLogCallback
	ResponseLog resty.ResponseLogCallback
}

// Client calls the Cloud Manager API.
type Client struct {
	opts Options
	rest *resty.Client
}

func New(opts Options) *Client {
	rest := resty.New().
		SetTransport(opts.Transport).
		SetTimeout(opts.Timeout).
		SetDebug(opts.Debug).
		SetDisableWarn(true).
		SetHeader("Accept", "application/json").
		SetRetryCount(opts.Retries).
		SetRetryWaitTime(opts.RetryWait).
		SetRetryMaxWaitTime(opts.RetryMaxWait).
		SetRetryAfter(retryAfter).
		AddRetryCondition(transient).
		SetRedirectPolicy(resty.DomainCheckRedirectPolicy(hostname(opts.EntryURL)))
	if opts.RequestLog != nil {
		rest.OnRequestLog(opts.RequestLog)
	}
	if opts.ResponseLog != nil {
		rest.OnResponseLog(opts.ResponseLog)
	}
	return &Client{opts: opts, rest: rest}
}

// RequestTimeout is the time limit of one request.
func (c *Client) RequestTimeout() time.Duration { return c.opts.Timeout }

// CallBudget is how long one call may take with its retries.
func (c *Client) CallBudget() time.Duration {
	retries := time.Duration(c.opts.Retries)
	return c.opts.Timeout*(retries+1) + c.opts.RetryMaxWait*retries
}

// transient retries a request that failed in passing and is safe to repeat.
// GET, PATCH (the body sets the whole value) and DELETE repeat safely; any other method, e.g. PUT starting an execution,
// is repeated only on 429 and 503, which tell that the request was not processed. After another failure of such a request,
// the caller finds out what happened instead.
func transient(response *resty.Response, err error) bool {
	if response == nil || response.Request == nil {
		return false
	}
	status := response.StatusCode()
	if status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable {
		return true
	}
	if !repeatable(response.Request.Method) {
		return false
	}
	return err != nil || status == http.StatusBadGateway || status == http.StatusGatewayTimeout
}

func repeatable(method string) bool {
	return method == http.MethodGet || method == http.MethodPatch || method == http.MethodDelete
}

// retryAfter honours the 'Retry-After' header of a 429 or 503 (in seconds), capped by the maximum retry wait;
// without it, the exponential backoff applies.
func retryAfter(_ *resty.Client, response *resty.Response) (time.Duration, error) {
	return RetryAfter(response.Header().Get("Retry-After")), nil
}

// RetryAfter parses a 'Retry-After' header given in seconds; zero when it is missing or a date.
func RetryAfter(value string) time.Duration {
	seconds, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || seconds <= 0 {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

// Rel is the key of an Adobe link relation, e.g. Rel("pipelines").
func (c *Client) Rel(name string) string {
	return c.opts.RelPrefix + name
}

// Follow resolves a link relation of a resource.
func (c *Client) Follow(links Links, rel string, vars map[string]string) (string, error) {
	link, ok := links[c.Rel(rel)]
	if !ok {
		return "", fmt.Errorf("Cloud Manager API response has no link '%s'; Adobe may have changed the API", rel)
	}
	return link.Expand(vars)
}

// Self is the link of a resource to itself.
func Self(links Links) (string, error) {
	link, ok := links["self"]
	if !ok {
		return "", fmt.Errorf("Cloud Manager API response has no link 'self'; Adobe may have changed the API")
	}
	return link.Href, nil
}

func (c *Client) Get(ctx context.Context, href string, result any) error {
	_, err := c.send(ctx, http.MethodGet, href, nil, result)
	return err
}

func (c *Client) Put(ctx context.Context, href string, body any, result any) error {
	_, err := c.send(ctx, http.MethodPut, href, body, result)
	return err
}

func (c *Client) Patch(ctx context.Context, href string, body any, result any) error {
	_, err := c.send(ctx, http.MethodPatch, href, body, result)
	return err
}

func (c *Client) Delete(ctx context.Context, href string) error {
	_, err := c.send(ctx, http.MethodDelete, href, nil, nil)
	return err
}

// GetAll reads every page of a list, following its 'next' links. Cloud Manager gives a 'next' link also on the last page,
// so paging ends on the total, an empty page, or a page read before (Adobe behavior cm-paging-next).
func GetAll[L Paged](ctx context.Context, c *Client, href string, items func(L) int) error {
	listed := 0
	seen := map[string]bool{}
	for href != "" && !seen[c.absolute(href)] {
		seen[c.absolute(href)] = true
		var list L
		if err := c.Get(ctx, href, &list); err != nil {
			return err
		}
		added := items(list)
		listed += added
		next, ok := list.nextLink()
		total, known := list.total()
		if !ok || added == 0 || (known && listed >= total) {
			return nil
		}
		href = next.Href
	}
	return nil
}

func (c *Client) send(ctx context.Context, method, href string, body any, result any) (*resty.Response, error) {
	request := c.rest.R().SetContext(ctx)
	if body != nil {
		request.SetHeader("Content-Type", "application/json").SetBody(body)
	}
	if result != nil {
		request.SetResult(result)
	}
	target := c.absolute(href)
	if host(target) != host(c.opts.EntryURL) {
		// the credentials go with every request, so they are sent nowhere but to the Cloud Manager API
		return nil, fmt.Errorf("Cloud Manager API link '%s' leads away from '%s'; refusing to send the credentials there", href, host(c.opts.EntryURL))
	}
	response, err := request.Execute(method, target)
	if err != nil {
		return nil, fmt.Errorf("cannot call Cloud Manager API (%s %s): %w", method, href, err)
	}
	if response.IsError() {
		return response, &APIError{Method: method, URL: href, StatusCode: response.StatusCode(), Status: response.Status(), Body: strings.TrimSpace(response.String())}
	}
	return response, nil
}

// absolute resolves a relative link against the entry URL's origin, as HAL links may be relative.
func (c *Client) absolute(href string) string {
	if strings.Contains(href, "://") {
		return href
	}
	origin := c.opts.EntryURL
	if i := strings.Index(origin, "://"); i >= 0 {
		if j := strings.Index(origin[i+3:], "/"); j >= 0 {
			origin = origin[:i+3+j]
		}
	}
	return origin + "/" + strings.TrimPrefix(href, "/")
}

// host is the host (with port) of an address; empty when it cannot be parsed.
func host(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return parsed.Host
}

// hostname is the host of an address without its port.
func hostname(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

// ErrToken marks a failure to obtain an access token; the request it was for was not sent.
var ErrToken = errors.New("cannot obtain an IMS access token for Cloud Manager")

// TokenFailure tells that a request was not sent as no access token was obtained.
func TokenFailure(err error) bool { return errors.Is(err, ErrToken) }

// APIError is a response with an error status; the raw body is kept for the details.
type APIError struct {
	Method     string
	URL        string
	StatusCode int
	Status     string
	Body       string
}

func (e *APIError) Error() string {
	message := fmt.Sprintf("Cloud Manager API answered %s %s with %s", e.Method, e.URL, e.Status)
	if detail := errorDetail(e.Body); detail != "" {
		message += ": " + detail
	}
	return message
}

// errorDetail is the human part of Adobe's error body ('title' or 'message', with the reasons of invalid parameters),
// otherwise the body shortened.
func errorDetail(body string) string {
	var parsed struct {
		Title         string `json:"title"`
		Message       string `json:"message"`
		ErrorMessage  string `json:"errorMessage"`
		InvalidParams []struct {
			Name   string `json:"name"`
			Reason string `json:"reason"`
		} `json:"invalidParams"`
	}
	if json.Unmarshal([]byte(body), &parsed) == nil {
		for _, detail := range []string{parsed.Title, parsed.Message, parsed.ErrorMessage} {
			if detail != "" {
				for _, param := range parsed.InvalidParams {
					detail += fmt.Sprintf(" %s: %s.", param.Name, param.Reason)
				}
				return detail
			}
		}
	}
	if len(body) > 200 {
		return body[:200] + "…"
	}
	return body
}

// Transient tells whether an error may pass when the request is made again: a network failure, a 5xx, 408 or 429,
// also when getting the access token. A configuration error or a missing program, environment or pipeline does not pass.
func Transient(err error) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return !Permanent(err)
	}
	var tokenErr *oauth2.RetrieveError
	if errors.As(err, &tokenErr) {
		return tokenErr.Response != nil && tokenErr.Response.StatusCode >= http.StatusInternalServerError
	}
	var urlErr *url.Error
	return errors.As(err, &urlErr)
}

// Permanent tells whether an error will repeat however often the request is made: an API answer of 4xx other than 408 and 429.
// Network errors, timeouts and 5xx pass, so a caller polling for a long time keeps trying.
func Permanent(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	code := apiErr.StatusCode
	return code >= 400 && code < 500 && code != http.StatusRequestTimeout && code != http.StatusTooManyRequests
}

// HasStatus tells whether the error is an API response with the given status code.
func HasStatus(err error, code int) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == code
}
