package pkg

import (
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"github.com/go-resty/resty/v2"
	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/instance"
	"net/http"
	nurl "net/url"
	"reflect"
	"sync"
	"time"
)

// HTTP Simplifies making requests to AEM instance. Handles authentication and URI auto-escaping.
type HTTP struct {
	instance *Instance
	baseURL  string
	// releaseUnreadable warns once that hibernation cannot be confirmed, instead of on every request of an await loop
	releaseUnreadable sync.Once
}

func NewHTTP(instance *Instance, baseURL string) *HTTP {
	return &HTTP{instance: instance, baseURL: baseURL}
}

func (h *HTTP) Client() *resty.Client {
	cv := h.instance.manager.aem.config.Values()
	client := resty.New()
	client.SetBaseURL(h.baseURL)
	client.SetTransport(h.Transport())
	client.SetDoNotParseResponse(true)
	client.SetTimeout(cv.GetDuration("instance.http.timeout"))
	client.SetDebug(cv.GetBool("instance.http.debug"))
	client.SetDisableWarn(cv.GetBool("instance.http.disable_warn"))
	client.OnRequestLog(redactRequestLog)
	client.OnResponseLog(redactResponseLog)
	if h.instance.IsCloud() && cv.GetBool("instance.cloud.dehibernate.auto") {
		client.SetRetryCount(1)
		client.AddRetryCondition(h.wakeHibernated)
	}
	return client
}

// wakeHibernated wakes a hibernated environment and lets resty send the request again.
// It runs between attempts, outside the request timeout, as waking takes minutes.
func (h *HTTP) wakeHibernated(_ *resty.Response, err error) bool {
	if _, ok := asHibernatedError(err); !ok {
		return false
	}
	environment, envErr := h.instance.CloudEnvironment()
	if envErr != nil {
		return false
	}
	if wakeErr := environment.wake(); wakeErr != nil {
		log.Errorf("%s > cannot wake the environment: %s", h.instance.IDColor(), wakeErr)
		return false
	}
	return true
}

// Transport authorizes requests with the instance credentials; usable by raw net/http clients too.
// TLS errors are ignored only for basic credentials, so an Adobe access token is never sent to an unverified host.
func (h *HTTP) Transport() http.RoundTripper {
	cv := h.instance.manager.aem.config.Values()
	base := http.DefaultTransport.(*http.Transport).Clone()
	if h.instance.Credentials().Type() == instance.CredentialsBasic && cv.GetBool("instance.http.ignore_ssl_errors") {
		base.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	return &instanceTransport{instance: h.instance, base: base}
}

func (h *HTTP) Request() *resty.Request {
	return h.Client().R()
}

func (h *HTTP) RequestWithTimeout(timeout time.Duration) *resty.Request {
	client := h.Client()
	client.SetTimeout(timeout)
	return client.R()
}

func (h *HTTP) RequestFormData(props map[string]any) *resty.Request {
	request := h.Request()
	for k, v := range props {
		rv := reflect.ValueOf(v)
		if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
			for i := 0; i < rv.Len(); i++ {
				request.FormData.Add(k, fmt.Sprintf("%v", rv.Index(i).Interface()))
			}
		} else {
			request.FormData.Add(k, fmt.Sprintf("%v", v))
		}
	}
	return request
}

func (h *HTTP) BasicAuthCredentials() string {
	auth := h.instance.User() + ":" + h.instance.Password()

	return base64.StdEncoding.EncodeToString([]byte(auth))
}

// redactRequestLog keeps credentials out of the debug log.
func redactRequestLog(log *resty.RequestLog) error {
	redactHeaders(log.Header, "Authorization", "Cookie")
	return nil
}

// redactResponseLog keeps session cookies (AEM's 'login-token') out of the debug log.
func redactResponseLog(log *resty.ResponseLog) error {
	redactHeaders(log.Header, "Set-Cookie")
	return nil
}

func redactHeaders(header http.Header, names ...string) {
	for _, name := range names {
		if header.Get(name) != "" {
			header.Set(name, "<redacted>")
		}
	}
}

func (h *HTTP) Port() string {
	urlConfig, _ := nurl.Parse(h.baseURL)
	port := urlConfig.Port()
	if port == "" {
		if urlConfig.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	return port
}

func (h *HTTP) Hostname() string {
	urlConfig, _ := nurl.Parse(h.baseURL)
	return urlConfig.Hostname()
}

func (h *HTTP) Address() string {
	return fmt.Sprintf("%s:%s", h.Hostname(), h.Port())
}

func (h *HTTP) BaseURL() string {
	return h.baseURL
}
