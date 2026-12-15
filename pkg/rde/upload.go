package rde

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azfile/file"
)

// upload writes a file to the Azure Files address an RDE answers an installation with, as Adobe's plugin does with the Azure SDK.
// The address is signed and short-lived, so it is kept out of messages.
func upload(ctx context.Context, address string, path string, client *http.Client) error {
	options := &file.ClientOptions{}
	if client != nil {
		options.Transport = client
	}
	options.Retry = policy.RetryOptions{MaxRetries: 3}
	target, err := file.NewClientWithNoCredential(address, options)
	if err != nil {
		return fmt.Errorf("cannot upload to the address the RDE gave (%s): %s", redact(address), scrub(err, address))
	}
	source, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("cannot read file '%s' to upload: %w", path, err)
	}
	defer func() { _ = source.Close() }()
	stat, err := source.Stat()
	if err != nil {
		return fmt.Errorf("cannot read file '%s' to upload: %w", path, err)
	}
	if _, err := target.Create(ctx, stat.Size(), nil); err != nil {
		return fmt.Errorf("cannot create the upload of '%s' at %s: %s", path, redact(address), scrub(err, address))
	}
	if err := target.UploadFile(ctx, source, nil); err != nil {
		return fmt.Errorf("cannot upload '%s' to %s: %s", path, redact(address), scrub(err, address))
	}
	return nil
}

// scrub drops the signature of the address from an error, as a network error names the whole address.
func scrub(err error, address string) string {
	message := err.Error()
	parsed, parseErr := url.Parse(address)
	if parseErr != nil || parsed.RawQuery == "" {
		return message
	}
	return strings.ReplaceAll(message, parsed.RawQuery, "REDACTED")
}

// redact keeps the host and path of a signed address and drops its signature.
func redact(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return "the upload address"
	}
	return parsed.Scheme + "://" + parsed.Host + parsed.Path
}
