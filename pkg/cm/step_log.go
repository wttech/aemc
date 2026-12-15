package cm

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"time"

	log "github.com/sirupsen/logrus"
)

// LogReader reads step and environment logs from the signed, short-lived addresses Cloud Manager gives. The addresses are
// outside the Cloud Manager API and carry their own authorization, so no credentials are sent there.
type LogReader struct {
	http *http.Client
	// Interval is how often a followed log is read again.
	Interval time.Duration
	now      func() time.Time
}

func NewLogReader(timeout, interval time.Duration) LogReader {
	return LogReader{http: &http.Client{Timeout: timeout}, Interval: interval, now: time.Now}
}

// Download copies the whole log.
func (r LogReader) Download(ctx context.Context, address string, w io.Writer) error {
	response, err := r.get(ctx, http.MethodGet, address, "")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return logStatusError(response)
	}
	_, err = io.Copy(w, response.Body)
	return err
}

// Tail is the last lines of the log; a line longer than maxLineLength is cut, so a huge line cannot hide the tail.
func (r LogReader) Tail(ctx context.Context, address string, lines int) ([]string, error) {
	response, err := r.get(ctx, http.MethodGet, address, "")
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, logStatusError(response)
	}
	var tail []string
	reader := bufio.NewReader(response.Body)
	for {
		line, err := readLine(reader)
		if line != "" || err == nil {
			tail = append(tail, line)
			if len(tail) > lines {
				tail = tail[1:]
			}
		}
		if err == io.EOF {
			return tail, nil
		}
		if err != nil {
			return tail, err
		}
	}
}

// maxLineLength is the longest line kept of a log tail.
const maxLineLength = 4096

// readLine reads a line of any length, keeping at most maxLineLength bytes of it.
func readLine(reader *bufio.Reader) (string, error) {
	var line []byte
	for {
		part, more, err := reader.ReadLine()
		if len(line) < maxLineLength {
			line = append(line, part[:min(len(part), maxLineLength-len(line))]...)
		}
		if err != nil || !more {
			return string(line), err
		}
	}
}

// ErrFollowInterrupted tells that following a step log was stopped, e.g. by Ctrl+C or a cancelled CI job.
var ErrFollowInterrupted = errors.New("following the step log interrupted")

// errAddressRefused tells that storage refused a signed address, which happens once it has expired.
var errAddressRefused = errors.New("storage refused the signed address of the log")

// maxFollowFailures is how many reads of the step state in a row may fail in passing before following gives up.
const maxFollowFailures = 10

// Follow copies the log as it grows while running says the step runs, then what was written last; it returns how much it copied.
// The signed address is short-lived, so address gives a new one when storage refuses the current one.
func (r LogReader) Follow(ctx context.Context, address func(context.Context) (string, error), w io.Writer, running func(context.Context) (bool, error)) (int64, error) {
	var offset int64
	current, err := address(ctx)
	if err != nil {
		return 0, err
	}
	failures, renewed := 0, false
	for {
		more, err := running(ctx)
		switch {
		case ctx.Err() != nil:
			return offset, ErrFollowInterrupted
		case err != nil && Transient(err) && failures < maxFollowFailures:
			failures++
			log.Warnf("cannot read the state of the step, trying again: %s", err)
			if pause(ctx, r.Interval) != nil {
				return offset, ErrFollowInterrupted
			}
			continue
		case err != nil:
			return offset, err
		}
		failures = 0
		read, err := r.readFrom(ctx, current, offset, w)
		offset += read
		switch {
		case ctx.Err() != nil:
			return offset, ErrFollowInterrupted
		case errors.Is(err, errAddressRefused) && !renewed:
			if current, err = address(ctx); err != nil {
				return offset, err
			}
			renewed = true
			continue
		case err != nil:
			return offset, err
		}
		renewed = false
		if !more {
			return offset, nil
		}
		if pause(ctx, r.Interval) != nil {
			return offset, ErrFollowInterrupted
		}
	}
}

// readFrom copies the log from offset on; zero when nothing was added (416) or the log is not written yet (404).
func (r LogReader) readFrom(ctx context.Context, address string, offset int64, w io.Writer) (int64, error) {
	byteRange := ""
	if offset > 0 {
		byteRange = fmt.Sprintf("bytes=%d-", offset)
	}
	response, err := r.get(ctx, http.MethodGet, address, byteRange)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusPartialContent:
		return io.Copy(w, response.Body)
	case http.StatusOK: // the range was ignored: skip what was copied before
		if _, err := io.CopyN(io.Discard, response.Body, offset); err != nil {
			return 0, nil
		}
		return io.Copy(w, response.Body)
	case http.StatusRequestedRangeNotSatisfiable, http.StatusNotFound:
		return 0, nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return 0, errAddressRefused
	default:
		return 0, logStatusError(response)
	}
}

// get reads a log, a part of it when byteRange is given, e.g. 'bytes=100-'.
func (r LogReader) get(ctx context.Context, method, address, byteRange string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, method, address, nil)
	if err != nil {
		return nil, fmt.Errorf("cannot read log: %w", redactAddress(err))
	}
	if byteRange != "" {
		request.Header.Set("Range", byteRange)
	}
	response, err := r.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("cannot read log: %w", redactAddress(err))
	}
	return response, nil
}

// logStatusError reports a failed read without the address, whose query is a secret granting access to the log.
func logStatusError(response *http.Response) error {
	return fmt.Errorf("cannot read log: storage answered with %s", response.Status)
}

// redactAddress drops the signed address from a transport error, as its query grants access to the log.
func redactAddress(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return fmt.Errorf("%s: %w", urlErr.Op, urlErr.Err)
	}
	return err
}

// signedAddress matches the signed address of a log in an API response: a redirect, or a link to a live log, whose query
// holds the signature.
var (
	signedAddress = regexp.MustCompile(`("redirect"\s*:\s*)"[^"]*"`)
	signedLink    = regexp.MustCompile(`("href"\s*:\s*"https?://[^"?]*)\?[^"]*"`)
)

// RedactSignedAddresses hides the signed addresses of logs in an API response body, e.g. in the debug log,
// as each grants access to a log.
func RedactSignedAddresses(body string) string {
	body = signedAddress.ReplaceAllString(body, `$1"<redacted>"`)
	return signedLink.ReplaceAllString(body, `$1?<redacted>"`)
}
