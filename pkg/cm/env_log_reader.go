package cm

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
)

// DownloadCompressed copies a log kept compressed (gzip), uncompressed.
func (r LogReader) DownloadCompressed(ctx context.Context, address string, w io.Writer) error {
	response, err := r.get(ctx, http.MethodGet, address, "")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return logStatusError(response)
	}
	unzipped, err := gzip.NewReader(response.Body)
	if err != nil {
		return fmt.Errorf("cannot uncompress log: %w", err)
	}
	defer unzipped.Close()
	if _, err := io.Copy(w, unzipped); err != nil {
		return fmt.Errorf("cannot uncompress log: %w", err)
	}
	return nil
}

// size is the length of a log as it is now.
func (r LogReader) size(ctx context.Context, address string) (int64, error) {
	response, err := r.get(ctx, http.MethodHead, address, "")
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		return 0, errAddressRefused
	case response.StatusCode != http.StatusOK:
		return 0, logStatusError(response)
	case response.ContentLength < 0:
		return 0, fmt.Errorf("cannot read log: storage gave no length of it")
	}
	return response.ContentLength, nil
}

// tailWindow is how much of the end of a live log is read first for its last lines; it grows until enough lines are read.
const (
	tailWindow    = 64 * 1024
	tailWindowMax = 16 * 1024 * 1024
)

// TailLive writes the last lines of a live log and returns its length, from which it is followed.
// The storage ignores a suffix range ('bytes=-N') and sends the whole log, so the length is read first and the end is read
// by an absolute range (Adobe behavior cm-log-suffix-range).
func (r LogReader) TailLive(ctx context.Context, address string, lines int, w io.Writer) (int64, error) {
	size, err := r.size(ctx, address)
	if err != nil || lines <= 0 || size == 0 {
		return size, err
	}
	for window := int64(tailWindow); ; window *= 4 {
		start := max(0, size-window)
		chunk, err := r.readRange(ctx, address, start, size)
		if err != nil {
			return 0, err
		}
		if start > 0 {
			// the first line is cut, unless the window starts right after a line break
			if i := bytes.IndexByte(chunk, '\n'); i >= 0 {
				chunk = chunk[i+1:]
			}
		}
		found := bytes.Split(bytes.TrimSuffix(chunk, []byte("\n")), []byte("\n"))
		if len(found) >= lines || start == 0 || window >= tailWindowMax {
			found = found[max(0, len(found)-lines):]
			if len(chunk) > 0 {
				if _, err := w.Write(append(bytes.Join(found, []byte("\n")), '\n')); err != nil {
					return 0, err
				}
			}
			return size, nil
		}
	}
}

// readRange reads the bytes of a log from start up to end (exclusive).
func (r LogReader) readRange(ctx context.Context, address string, start, end int64) ([]byte, error) {
	response, err := r.get(ctx, http.MethodGet, address, fmt.Sprintf("bytes=%d-%d", start, end-1))
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusPartialContent:
		return io.ReadAll(response.Body)
	case http.StatusOK: // the range was ignored
		if _, err := io.CopyN(io.Discard, response.Body, start); err != nil {
			return nil, fmt.Errorf("cannot read log: %w", err)
		}
		return io.ReadAll(io.LimitReader(response.Body, end-start))
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, errAddressRefused
	default:
		return nil, logStatusError(response)
	}
}

// LiveLog is the file a log is being written to: its day and its signed address.
type LiveLog struct {
	Date    string
	Address string
}

// rolloverPolls is after how many reads without news a followed log of a past day is looked up again for the next day's file.
const rolloverPolls = 30

// FollowLive copies what is added to a live log, from offset on, until ctx ends, which is how following ends.
// live gives the newest file anew: when storage refuses the signed address (it expires after a day), and, once the day of
// the followed file is over, until the next day's file appears, which is then followed from its start; a day without
// anything logged has no file at all (Adobe behavior cm-log-live-newest).
func (r LogReader) FollowLive(ctx context.Context, live func(context.Context) (LiveLog, error), current LiveLog, offset int64, w io.Writer) error {
	failures, idle, renewed := 0, 0, false
	for {
		read, err := r.readFrom(ctx, current.Address, offset, w)
		offset += read
		switch {
		case ctx.Err() != nil:
			return nil
		case errors.Is(err, errAddressRefused) && !renewed:
			next, err := r.renew(ctx, live, &failures)
			if err != nil {
				return lo.Ternary(ctx.Err() != nil, nil, err)
			}
			if next.Date != current.Date {
				log.Infof("log of %s begun", next.Date)
				offset = 0
			}
			current, renewed = next, true
			continue
		case err != nil && failures < maxFollowFailures:
			failures++
			log.Warnf("cannot read the log, trying again: %s", err)
		case err != nil:
			return err
		default:
			failures, renewed = 0, false
		}
		if read == 0 && err == nil {
			idle++
		} else {
			idle = 0
		}
		if idle >= rolloverPolls && LogDay(r.now()) > current.Date {
			idle = 0
			next, err := r.renew(ctx, live, &failures)
			if err != nil {
				return lo.Ternary(ctx.Err() != nil, nil, err)
			}
			if next.Date > current.Date {
				// what was written to the past day while its successor appeared
				if _, err := r.readFrom(ctx, current.Address, offset, w); err != nil {
					log.Warnf("cannot read the end of the log of %s: %s", current.Date, err)
				}
				log.Infof("log of %s begun", next.Date)
				current, offset = next, 0
				continue
			}
		}
		if pause(ctx, r.Interval) != nil {
			return nil
		}
	}
}

// renew looks up the newest file of a followed log, trying again on failures that pass.
func (r LogReader) renew(ctx context.Context, live func(context.Context) (LiveLog, error), failures *int) (LiveLog, error) {
	for {
		next, err := live(ctx)
		switch {
		case err == nil:
			return next, nil
		case ctx.Err() != nil:
			return LiveLog{}, ctx.Err()
		case Transient(err) && *failures < maxFollowFailures:
			*failures++
			log.Warnf("cannot look up the log, trying again: %s", err)
			if pause(ctx, r.Interval) != nil {
				return LiveLog{}, ctx.Err()
			}
		default:
			return LiveLog{}, err
		}
	}
}
