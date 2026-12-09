package cm

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// LogReader reads step logs from the signed, short-lived addresses Cloud Manager gives. The addresses are outside the
// Cloud Manager API and carry their own authorization, so no credentials are sent there.
type LogReader struct {
	http *http.Client
	// Interval is how often a followed log is read again.
	Interval time.Duration
}

func NewLogReader(timeout, interval time.Duration) LogReader {
	return LogReader{http: &http.Client{Timeout: timeout}, Interval: interval}
}

// Download copies the whole log.
func (r LogReader) Download(ctx context.Context, address string, w io.Writer) error {
	response, err := r.get(ctx, address, 0)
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

// Tail is the last lines of the log.
func (r LogReader) Tail(ctx context.Context, address string, lines int) ([]string, error) {
	response, err := r.get(ctx, address, 0)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, logStatusError(response)
	}
	var tail []string
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		tail = append(tail, scanner.Text())
		if len(tail) > lines {
			tail = tail[1:]
		}
	}
	return tail, scanner.Err()
}

// Follow copies the log as it grows while running says the step runs, then copies what was written last.
func (r LogReader) Follow(ctx context.Context, address string, w io.Writer, running func(context.Context) (bool, error)) error {
	var offset int64
	for {
		more, err := running(ctx)
		if err != nil {
			return err
		}
		read, err := r.readFrom(ctx, address, offset, w)
		if err != nil {
			return err
		}
		offset += read
		if !more {
			return nil
		}
		if read == 0 {
			if err := pause(ctx, r.Interval); err != nil {
				return err
			}
		}
	}
}

// readFrom copies the log from offset on; zero when nothing was added (416) or the log is not written yet (404).
func (r LogReader) readFrom(ctx context.Context, address string, offset int64, w io.Writer) (int64, error) {
	response, err := r.get(ctx, address, offset)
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
	default:
		return 0, logStatusError(response)
	}
}

func (r LogReader) get(ctx context.Context, address string, offset int64) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("cannot read step log: %w", redactAddress(err))
	}
	if offset > 0 {
		request.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	response, err := r.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("cannot read step log: %w", redactAddress(err))
	}
	return response, nil
}

// logStatusError reports a failed read without the address, whose query is a secret granting access to the log.
func logStatusError(response *http.Response) error {
	return fmt.Errorf("cannot read step log: storage answered with %s", response.Status)
}

// redactAddress drops the signed address from a transport error, as its query grants access to the log.
func redactAddress(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return fmt.Errorf("%s: %w", urlErr.Op, urlErr.Err)
	}
	return err
}
