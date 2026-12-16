package httpx

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// Origin is the scheme and host of an address (RFC 6454), e.g. 'https://cloudmanager.adobe.io'; empty when the address has none.
func Origin(address string) string {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	return strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host)
}

// Scheme is the lower-case scheme of an address, e.g. 'https'; empty when it has none.
func Scheme(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.ToLower(parsed.Scheme)
}

// SameOrigin tells whether two addresses share scheme and host, so credentials meant for one may go to the other.
func SameOrigin(address, other string) bool {
	origin := Origin(address)
	return origin != "" && origin == Origin(other)
}

// maxRedirects is the limit net/http applies by default.
const maxRedirects = 10

// RedirectWithin is a redirect policy (http.Client.CheckRedirect) that follows redirects only within the origin of base.
// A client whose transport adds credentials to every request would otherwise send them wherever a redirect points,
// also to plain HTTP.
func RedirectWithin(base string) func(*http.Request, []*http.Request) error {
	return func(request *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return errors.New("stopped after 10 redirects")
		}
		if !SameOrigin(base, request.URL.String()) {
			return fmt.Errorf("redirect to '%s' leads away from '%s'; refusing to send the credentials there", Origin(request.URL.String()), Origin(base))
		}
		return nil
	}
}

// KeepsCredentials tells whether a request to target may carry credentials meant for base: its host name or one of the
// trusted ones, and not plain HTTP when base is HTTPS. Ports do not matter, so moving from HTTP to HTTPS on the same host
// keeps them, as net/http keeps the Authorization header on a redirect within a host.
func KeepsCredentials(base string, target *url.URL, trusted ...string) bool {
	parsed, err := url.Parse(base)
	if err != nil || target == nil {
		return false
	}
	if strings.EqualFold(parsed.Scheme, "https") && !strings.EqualFold(target.Scheme, "https") {
		return false
	}
	host := strings.ToLower(target.Hostname())
	for _, allowed := range append([]string{parsed.Hostname()}, trusted...) {
		if host != "" && host == strings.ToLower(allowed) {
			return true
		}
	}
	return false
}
