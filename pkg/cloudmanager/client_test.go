package cloudmanager

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"golang.org/x/oauth2"
)

func TestRetryAfter(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 30*time.Second, RetryAfter("30"))
	assert.Equal(t, 30*time.Second, RetryAfter(" 30 "))
	assert.Zero(t, RetryAfter(""))
	assert.Zero(t, RetryAfter("0"))
	assert.Zero(t, RetryAfter("-5"))
	assert.Zero(t, RetryAfter("Wed, 21 Oct 2026 07:28:00 GMT"), "a date falls back to the backoff")
}

func TestPermanent(t *testing.T) {
	t.Parallel()
	for code, expected := range map[int]bool{
		http.StatusBadRequest: true, http.StatusUnauthorized: true, http.StatusForbidden: true, http.StatusNotFound: true, http.StatusPreconditionFailed: true,
		http.StatusRequestTimeout: false, http.StatusTooManyRequests: false, http.StatusInternalServerError: false, http.StatusBadGateway: false, http.StatusServiceUnavailable: false,
	} {
		err := fmt.Errorf("wrapped: %w", &APIError{StatusCode: code})
		assert.Equal(t, expected, Permanent(err), "status %d", code)
	}
	assert.False(t, Permanent(errors.New("connection reset by peer")), "network errors pass")
}

func TestTransient(t *testing.T) {
	t.Parallel()
	assert.True(t, Transient(&APIError{StatusCode: http.StatusServiceUnavailable}))
	assert.True(t, Transient(&APIError{StatusCode: http.StatusTooManyRequests}))
	assert.False(t, Transient(&APIError{StatusCode: http.StatusForbidden}))
	assert.True(t, Transient(fmt.Errorf("call: %w", &url.Error{Op: "Get", URL: "https://x", Err: errors.New("connection reset by peer")})))
	assert.True(t, Transient(&url.Error{Err: &oauth2.RetrieveError{Response: &http.Response{StatusCode: http.StatusBadGateway}}}))
	assert.False(t, Transient(&url.Error{Err: &oauth2.RetrieveError{Response: &http.Response{StatusCode: http.StatusUnauthorized}}}), "wrong credentials do not pass")
	assert.False(t, Transient(errors.New("environment 'x' not found")))
}

func TestClientSendsCredentialsOnlyToAPI(t *testing.T) {
	t.Parallel()
	client := New(Options{EntryURL: "https://cloudmanager.example/api/tenants", Transport: http.DefaultTransport})
	err := client.Get(context.Background(), "https://elsewhere.example/api/x", nil)
	assert.ErrorContains(t, err, "refusing to send the credentials there")
}
