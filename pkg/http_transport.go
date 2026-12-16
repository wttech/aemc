package pkg

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	nurl "net/url"
	"strings"

	log "github.com/sirupsen/logrus"

	"github.com/wttech/aemc/pkg/common/httpx"
	"github.com/wttech/aemc/pkg/ims"
	"github.com/wttech/aemc/pkg/instance"
)

// ConsolePath is the OSGi Web Console, which AEM as a Cloud Service does not expose (Adobe behavior aemcs-osgi-console).
const ConsolePath = "/system/console"

// instanceTransport authorizes every request to an instance with its credentials, in one place for resty and raw net/http.
// A request that already carries its own Authorization header (e.g. checking a user's password) is sent as it is.
type instanceTransport struct {
	instance *Instance
	base     http.RoundTripper
}

func (t *instanceTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if t.instance.IsCloud() && strings.HasPrefix(request.URL.Path, ConsolePath) {
		return nil, fmt.Errorf("the OSGi Web Console (%s) is not available on AEM as a Cloud Service", ConsolePath)
	}
	response, err := t.authorize(request)
	if err != nil {
		return nil, err
	}
	return t.recognizeHibernation(request, response)
}

func (t *instanceTransport) authorize(request *http.Request) (*http.Response, error) {
	if request.Header.Get("Authorization") != "" || !t.keepsCredentials(request.URL) {
		return t.base.RoundTrip(request)
	}
	credentials := t.instance.Credentials()
	if basic, ok := credentials.(instance.BasicCredentials); ok {
		authorized := request.Clone(request.Context())
		authorized.SetBasicAuth(basic.User, basic.Password)
		return t.base.RoundTrip(authorized)
	}
	source, err := t.instance.manager.aem.IMSManager().TokenSource(credentials)
	if err != nil {
		return nil, fmt.Errorf("cannot use credentials of type '%s': %w", credentials.Type(), err)
	}
	response, err := t.sendWithToken(request, source)
	if err != nil || response.StatusCode != http.StatusUnauthorized {
		return response, err
	}
	source.Invalidate()
	if source.Refreshable() && !replayable(request) {
		closeBody(response)
		return nil, fmt.Errorf("AEM rejected the access token (401 Unauthorized) of a request that cannot be resent; run it again, a new token is issued")
	}
	if source.Refreshable() {
		closeBody(response)
		retried, err := rewind(request)
		if err != nil {
			return nil, err
		}
		response, err = t.sendWithToken(retried, source)
		if err != nil || response.StatusCode != http.StatusUnauthorized {
			return response, err
		}
	}
	closeBody(response)
	return nil, unauthorizedError(credentials.Type())
}

// keepsCredentials limits the credentials to the instance's host, and for AEM as a Cloud Service also to the author of
// its environment, which serves the AEM Developer Console API for every tier. A redirect elsewhere gets none,
// as net/http drops the Authorization header there, but this transport would add them again.
func (t *instanceTransport) keepsCredentials(target *nurl.URL) bool {
	var trusted []string
	if host, ok := t.instance.CloudHost(); ok {
		if author, err := nurl.Parse(host.AuthorURL()); err == nil {
			trusted = append(trusted, author.Hostname())
		}
	}
	return httpx.KeepsCredentials(t.instance.HTTP().BaseURL(), target, trusted...)
}

func (t *instanceTransport) sendWithToken(request *http.Request, source *ims.CachedSource) (*http.Response, error) {
	token, err := source.Token()
	if err != nil {
		return nil, fmt.Errorf("cannot obtain an IMS access token: %w", err)
	}
	authorized := request.Clone(request.Context())
	token.SetAuthHeader(authorized)
	return t.base.RoundTrip(authorized)
}

// hibernationPageMaxSize bounds Adobe's hibernation page (about 1 kB), so larger pages are passed on without being read.
const hibernationPageMaxSize = 8 * 1024

// recognizeHibernation turns Adobe's hibernation page into a HibernatedError.
// A hibernated environment answers 200 with that page on every path, so a status code never signals it (Adobe behavior aemcs-hibernation-page).
// Only a small HTML page carrying the marker is read, and the release state confirms it; otherwise the response is passed on intact.
func (t *instanceTransport) recognizeHibernation(request *http.Request, response *http.Response) (*http.Response, error) {
	cv := t.instance.manager.aem.config.Values()
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/html") || response.ContentLength > hibernationPageMaxSize {
		return response, nil
	}
	if strings.HasPrefix(request.URL.Path, cv.GetString("instance.cloud.devconsole.path")) {
		return response, nil
	}
	environment, err := t.instance.CloudEnvironment()
	if err != nil {
		return response, nil
	}
	head, err := io.ReadAll(io.LimitReader(response.Body, hibernationPageMaxSize+1))
	if err != nil {
		closeBody(response)
		return nil, err
	}
	response.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(head), response.Body), response.Body}
	marker := strings.ToLower(cv.GetString("instance.cloud.hibernation.marker"))
	if len(head) > hibernationPageMaxSize || marker == "" || !strings.Contains(strings.ToLower(string(head)), marker) {
		return response, nil
	}
	sleeping, err := environment.sleeping()
	if err != nil {
		// e.g. a moved AEM Developer Console API, which would otherwise silently disable recognizing hibernation
		t.instance.HTTP().releaseUnreadable.Do(func() {
			log.Warnf("%s > response looks like the hibernation page, but the release state cannot confirm it: %s", t.instance.IDColor(), err)
		})
		return response, nil
	}
	if sleeping == nil {
		return response, nil
	}
	closeBody(response)
	return nil, sleeping
}

func unauthorizedError(credentialsType instance.CredentialsType) error {
	if credentialsType == instance.CredentialsBearer {
		return fmt.Errorf("AEM rejected the access token (401 Unauthorized); a Local Development Token lasts 24 hours, get a new one in the AEM Developer Console")
	}
	return fmt.Errorf("AEM rejected the access token of the technical account (401 Unauthorized); check that the technical account JSON is current in the AEM Developer Console")
}

func replayable(request *http.Request) bool {
	return request.Body == nil || request.Body == http.NoBody || request.GetBody != nil
}

func rewind(request *http.Request) (*http.Request, error) {
	result := request.Clone(request.Context())
	if request.GetBody != nil {
		body, err := request.GetBody()
		if err != nil {
			return nil, fmt.Errorf("cannot resend request: %w", err)
		}
		result.Body = body
	}
	return result, nil
}

func closeBody(response *http.Response) {
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
}
