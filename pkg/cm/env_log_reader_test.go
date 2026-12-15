package cm

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// liveLogs serves log files as the storage does: absolute ranges are honoured, a suffix range is not, and an address
// with a revoked signature is refused.
type liveLogs struct {
	mu      sync.Mutex
	files   map[string]string
	revoked map[string]bool
	ranges  []string
}

func (l *liveLogs) serve(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	content, ok := l.files[r.URL.Path]
	refused := l.revoked[r.URL.Query().Get("sig")]
	l.ranges = append(l.ranges, r.Header.Get("Range"))
	l.mu.Unlock()
	switch {
	case refused:
		w.WriteHeader(http.StatusForbidden)
	case !ok:
		w.WriteHeader(http.StatusNotFound)
	default:
		if strings.HasPrefix(r.Header.Get("Range"), "bytes=-") {
			r.Header.Del("Range")
		}
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader(content))
	}
}

func (l *liveLogs) set(path, content string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.files[path] = content
}

func (l *liveLogs) revoke(sig string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.revoked[sig] = true
}

func newLiveLogs(t *testing.T, files map[string]string) (*liveLogs, string) {
	logs := &liveLogs{files: files, revoked: map[string]bool{}}
	server := httptest.NewServer(http.HandlerFunc(logs.serve))
	t.Cleanup(server.Close)
	return logs, server.URL
}

type lockedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

func TestLogReaderTailLive(t *testing.T) {
	var long strings.Builder
	for i := 1; i <= 20000; i++ {
		fmt.Fprintf(&long, "line %d\n", i)
	}
	logs, url := newLiveLogs(t, map[string]string{"/long.log": long.String(), "/short.log": "one\ntwo", "/empty.log": ""})
	reader := NewLogReader(time.Minute, time.Millisecond)

	var out bytes.Buffer
	size, err := reader.TailLive(context.Background(), url+"/long.log?sig=s", 3, &out)
	require.NoError(t, err)
	assert.Equal(t, "line 19998\nline 19999\nline 20000\n", out.String())
	assert.Equal(t, int64(long.Len()), size, "following goes on from the end")
	for _, byteRange := range logs.ranges {
		assert.False(t, strings.HasPrefix(byteRange, "bytes=-"), "the storage ignores a suffix range and would send the whole log")
	}

	out.Reset()
	_, err = reader.TailLive(context.Background(), url+"/long.log?sig=s", 9000, &out)
	require.NoError(t, err)
	assert.Equal(t, 9000, strings.Count(out.String(), "\n"), "the window grows until it holds the lines")
	assert.True(t, strings.HasPrefix(out.String(), "line 11001\n"))

	out.Reset()
	size, err = reader.TailLive(context.Background(), url+"/short.log?sig=s", 10, &out)
	require.NoError(t, err)
	assert.Equal(t, "one\ntwo\n", out.String(), "the line being written is shown too")
	assert.Equal(t, int64(7), size)

	out.Reset()
	size, err = reader.TailLive(context.Background(), url+"/empty.log?sig=s", 10, &out)
	require.NoError(t, err)
	assert.Empty(t, out.String())
	assert.Zero(t, size)
}

func TestLogReaderDownloadCompressed(t *testing.T) {
	var zipped bytes.Buffer
	writer := gzip.NewWriter(&zipped)
	_, _ = writer.Write([]byte("one\ntwo\n"))
	require.NoError(t, writer.Close())
	_, url := newLiveLogs(t, map[string]string{"/a.log.gz": zipped.String(), "/plain.log": "not compressed"})
	reader := NewLogReader(time.Minute, time.Millisecond)

	var out bytes.Buffer
	require.NoError(t, reader.DownloadCompressed(context.Background(), url+"/a.log.gz?sig=secret", &out))
	assert.Equal(t, "one\ntwo\n", out.String())

	err := reader.DownloadCompressed(context.Background(), url+"/missing.log.gz?sig=secret", &out)
	assert.ErrorContains(t, err, "404")
	assert.NotContains(t, err.Error(), "secret")
	assert.ErrorContains(t, reader.DownloadCompressed(context.Background(), url+"/plain.log?sig=secret", &out), "cannot uncompress log")
}

func TestLogReaderFollowLiveRenews(t *testing.T) {
	logs, url := newLiveLogs(t, map[string]string{"/d1.log": "one\n"})
	reader := NewLogReader(time.Minute, time.Millisecond)
	reader.now = func() time.Time { return time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC) }
	var lookups int
	live := func(context.Context) (LiveLog, error) {
		lookups++
		return LiveLog{Date: "2026-03-01", Address: fmt.Sprintf("%s/d1.log?sig=%d", url, lookups)}, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := &lockedBuffer{}
	done := make(chan error)
	go func() {
		done <- reader.FollowLive(ctx, live, LiveLog{Date: "2026-03-01", Address: url + "/d1.log?sig=0"}, 0, out)
	}()

	require.Eventually(t, func() bool { return out.String() == "one\n" }, 5*time.Second, time.Millisecond)
	logs.revoke("0") // the signature expired
	logs.set("/d1.log", "one\ntwo\n")
	require.Eventually(t, func() bool { return out.String() == "one\ntwo\n" }, 5*time.Second, time.Millisecond, "a refused address is renewed and the log goes on where it was")
	cancel()
	require.NoError(t, <-done)
	assert.Equal(t, 1, lookups)
}

func TestLogReaderFollowLiveRollover(t *testing.T) {
	logs, url := newLiveLogs(t, map[string]string{"/d1.log": "late on day one\n"})
	reader := NewLogReader(time.Minute, time.Millisecond)
	reader.now = func() time.Time { return time.Date(2026, 3, 2, 0, 1, 0, 0, time.UTC) } // past midnight
	var mu sync.Mutex
	newest := LiveLog{Date: "2026-03-01", Address: url + "/d1.log?sig=1"}
	live := func(context.Context) (LiveLog, error) {
		mu.Lock()
		defer mu.Unlock()
		return newest, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := &lockedBuffer{}
	done := make(chan error)
	go func() { done <- reader.FollowLive(ctx, live, newest, 0, out) }()

	require.Eventually(t, func() bool { return out.String() == "late on day one\n" }, 5*time.Second, time.Millisecond)
	time.Sleep(50 * time.Millisecond) // the next day has no file until something is logged
	logs.set("/d1.log", "late on day one\nlast on day one\n")
	logs.set("/d2.log", "first on day two\n")
	mu.Lock()
	newest = LiveLog{Date: "2026-03-02", Address: url + "/d2.log?sig=2"}
	mu.Unlock()
	require.Eventually(t, func() bool { return out.String() == "late on day one\nlast on day one\nfirst on day two\n" }, 5*time.Second, time.Millisecond,
		"the rest of the day is read, then the next day from its start")
	cancel()
	require.NoError(t, <-done)
}

func TestRedactSignedLogLinks(t *testing.T) {
	body := `{"_links": {"http://ns.adobe.com/adobecloud/rel/logs/tail": {"href": "https://logs.blob.core.windows.net/a.log?sv=1&sig=secret"}, "self": {"href": "/api/program/1?x=1"}}}`
	redacted := RedactSignedAddresses(body)
	assert.NotContains(t, redacted, "secret")
	assert.Contains(t, redacted, `"https://logs.blob.core.windows.net/a.log?<redacted>"`)
	assert.Contains(t, redacted, `"/api/program/1?x=1"`, "links within the API are kept")
}

func TestAPIErrorTellsInvalidParams(t *testing.T) {
	err := &APIError{Method: "GET", URL: "/logs", Status: "400 Bad Request", Body: `{"status":400,"title":"Validation failed.","invalidParams":[{"name":"days","reason":"days should be between 1 and 7"}]}`}
	assert.Equal(t, "Cloud Manager API answered GET /logs with 400 Bad Request: Validation failed. days: days should be between 1 and 7.", err.Error())
}

func TestLogReaderFollowLiveInterruptedWhileLookingUp(t *testing.T) {
	_, url := newLiveLogs(t, map[string]string{"/d1.log": "one\n"})
	reader := NewLogReader(time.Minute, time.Millisecond)
	reader.now = func() time.Time { return time.Date(2026, 3, 2, 0, 1, 0, 0, time.UTC) } // past midnight, so the next day is looked up
	ctx, cancel := context.WithCancel(context.Background())
	live := func(ctx context.Context) (LiveLog, error) {
		cancel() // Ctrl+C while the API is asked
		<-ctx.Done()
		return LiveLog{}, ctx.Err()
	}
	err := reader.FollowLive(ctx, live, LiveLog{Date: "2026-03-01", Address: url + "/d1.log?sig=1"}, 0, &bytes.Buffer{})
	assert.NoError(t, err, "interrupting is how following ends, whatever it was doing")
}
