package pkg_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/samber/lo"
	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg/cm"
)

const cmLogsPath = "/api/program/1/environment/100/logs"

// blobStore serves logs as the storage behind Cloud Manager does: absolute ranges are honoured, a suffix range is not.
type blobStore struct {
	server   *httptest.Server
	mu       sync.Mutex
	files    map[string][]byte
	requests []string
}

func newBlobStore(t *testing.T, files map[string][]byte) *blobStore {
	s := &blobStore{files: files}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.requests = append(s.requests, r.Method+" "+r.URL.Path)
		content, ok := s.files[r.URL.Path]
		content = bytes.Clone(content)
		s.mu.Unlock()
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if strings.HasPrefix(r.Header.Get("Range"), "bytes=-") {
			r.Header.Del("Range")
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(content))
	}))
	t.Cleanup(s.server.Close)
	return s
}

func (s *blobStore) append(path, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[path] = append(s.files[path], text...)
}

func (s *blobStore) requested(path string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return lo.ContainsBy(s.requests, func(request string) bool { return strings.HasSuffix(request, path) })
}

func gzipped(t *testing.T, text string) []byte {
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	_, err := writer.Write([]byte(text))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	return buffer.Bytes()
}

// logFixture is a fixture whose signed addresses lead to the blob store.
func logFixture(t *testing.T, name string, blob *blobStore) cmReply {
	data, err := os.ReadFile(filepath.Join(cmFixtures, name+".json"))
	require.NoError(t, err)
	return cmReply{status: http.StatusOK, body: strings.ReplaceAll(string(data), "{{blob}}", blob.server.URL)}
}

// logsFixture is a fake Cloud Manager serving the logs of 'acme-dev' from the blob store.
func logsFixture(t *testing.T, files map[string][]byte) (*fakeCloudManager, *blobStore, cm.EnvironmentLogs) {
	blob := newBlobStore(t, files)
	fake := newFakeCloudManager(t, map[string][]cmReply{
		"GET " + cmLogsPath:               {logFixture(t, "program/1/environment/100/logs", blob)},
		"GET " + cmLogsPath + "/download": {logFixture(t, "program/1/environment/100/logs-download", blob)},
	})
	logs, err := fake.aem(t).CloudManager().EnvironmentLogs(context.Background(), "", "acme-dev")
	require.NoError(t, err)
	return fake, blob, logs
}

func (f *fakeCloudManager) queries(route string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var queries []string
	for _, r := range f.requests {
		if r.Method+" "+r.URL.Path == route {
			queries = append(queries, r.URL.RawQuery)
		}
	}
	return queries
}

var publishError = cm.LogOption{Service: "publish", Name: "aemerror"}

func TestCloudManagerLogList(t *testing.T) {
	t.Parallel()
	fake, _, logs := logsFixture(t, map[string][]byte{})
	files, err := logs.List(context.Background(), cm.LogQuery{Services: []string{"publish", "dispatcher"}, Days: 2})
	require.NoError(t, err)
	assert.Len(t, files, 3)
	assert.Equal(t, []string{"days=2&service=publish&service=dispatcher"}, fake.queries("GET "+cmLogsPath),
		"several services are repeated parameters, and no name selects every name")
}

func TestCloudManagerLogListRefusesUnknownLog(t *testing.T) {
	t.Parallel()
	fake, _, logs := logsFixture(t, map[string][]byte{})
	_, err := logs.List(context.Background(), cm.LogQuery{Services: []string{"publsh"}, Days: 1})
	assert.ErrorContains(t, err, "keeps no log of service 'publsh'; it keeps logs of author (aemaccess, aemerror, aemrequest, cdn)")
	_, err = logs.List(context.Background(), cm.LogQuery{Services: []string{"dispatcher"}, Names: []string{"aemerror"}, Days: 1})
	assert.ErrorContains(t, err, "keeps no log 'aemerror' of service 'dispatcher'")
	assert.Zero(t, fake.count("GET "+cmLogsPath), "a typo is told before any request")
}

func TestCloudManagerLogDownloadNewestReadsLiveFile(t *testing.T) {
	t.Parallel()
	_, blob, logs := logsFixture(t, map[string][]byte{
		"/logs/publish_aemerror_2026-03-02.log":         []byte("newest, up to now\n"),
		"/logs/gzip/publish_aemerror_2026-03-01.log.gz": gzipped(t, "older\n"),
	})
	var out bytes.Buffer
	files, err := logs.Download(context.Background(), publishError, cm.DownloadOptions{}, &out)
	require.NoError(t, err)
	assert.Equal(t, "newest, up to now\n", out.String())
	require.Len(t, files, 1)
	assert.Equal(t, "2026-03-02", files[0].Date)
	assert.False(t, blob.requested(".log.gz"), "the compressed copy lags the live file")
}

func TestCloudManagerLogDownloadDays(t *testing.T) {
	t.Parallel()
	fake, _, logs := logsFixture(t, map[string][]byte{
		"/logs/publish_aemerror_2026-03-02.log":         []byte("second\n"),
		"/logs/gzip/publish_aemerror_2026-03-01.log.gz": gzipped(t, "first\n"),
	})
	var out bytes.Buffer
	files, err := logs.Download(context.Background(), publishError, cm.DownloadOptions{Days: 2}, &out)
	require.NoError(t, err)
	assert.Equal(t, "first\nsecond\n", out.String(), "days follow one another, oldest first")
	assert.Len(t, files, 2)
	assert.Equal(t, []string{"service=publish&name=aemerror&date=2026-03-01"}, fake.queries("GET "+cmLogsPath+"/download"))
}

func TestCloudManagerLogDownloadUnlistedDate(t *testing.T) {
	t.Parallel()
	fake, _, logs := logsFixture(t, map[string][]byte{})
	_, err := logs.Download(context.Background(), publishError, cm.DownloadOptions{Date: "2026-02-27"}, &bytes.Buffer{})
	assert.ErrorContains(t, err, "has no log publish aemerror of 2026-02-27; it has one of 2026-03-01, 2026-03-02")
	assert.Zero(t, fake.count("GET "+cmLogsPath+"/download"), "a day without a log has a download link to an unsigned address")
	assert.Equal(t, []string{"days=7&name=aemerror&service=publish"}, fake.queries("GET "+cmLogsPath))
}

// syncBuffer is written by a followed log while the test reads it.
type syncBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

func TestCloudManagerLogTail(t *testing.T) {
	t.Parallel()
	path := "/logs/publish_aemerror_2026-03-02.log"
	_, blob, logs := logsFixture(t, map[string][]byte{path: []byte("one\ntwo\nthree\n")})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := &syncBuffer{}
	done := make(chan error)
	go func() { done <- logs.Tail(ctx, publishError, 2, out) }()

	require.Eventually(t, func() bool { return out.String() == "two\nthree\n" }, 5*time.Second, time.Millisecond, "the last lines first")
	blob.append(path, "four\n")
	require.Eventually(t, func() bool { return out.String() == "two\nthree\nfour\n" }, 5*time.Second, time.Millisecond, "then what is added")
	cancel()
	assert.NoError(t, <-done, "interrupting is how following ends")
}

// The logger is global, so this test does not run in parallel with others that check it.
func TestCloudManagerLogTailOfPastDay(t *testing.T) {
	hook := logtest.NewGlobal()
	defer hook.Reset()
	_, _, logs := logsFixture(t, map[string][]byte{"/logs/publish_aemerror_2026-03-02.log": []byte("last words\n")})
	logs.Environment.Status = "hibernated"
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	out := &syncBuffer{}
	require.NoError(t, logs.Tail(ctx, publishError, 10, out))
	assert.Equal(t, "last words\n", out.String(), "the newest day is followed, as today has no log yet")
	warned := false
	for _, entry := range hook.AllEntries() {
		if entry.Level == logrus.WarnLevel && strings.Contains(entry.Message, "the newest log publish aemerror is of 2026-03-02") &&
			strings.Contains(entry.Message, "the environment is hibernated") {
			warned = true
		}
	}
	assert.True(t, warned, "a day without anything logged has no log, which is told with the environment status")
}

func TestCloudManagerLogTailNeedsLiveAddress(t *testing.T) {
	t.Parallel()
	blob := newBlobStore(t, map[string][]byte{})
	reply := logFixture(t, "program/1/environment/100/logs", blob)
	reply.body = strings.ReplaceAll(reply.body, "logs/tail", "logs/other")
	fake := newFakeCloudManager(t, map[string][]cmReply{"GET " + cmLogsPath: {reply}})
	logs, err := fake.aem(t).CloudManager().EnvironmentLogs(context.Background(), "", "acme-dev")
	require.NoError(t, err)
	err = logs.Tail(context.Background(), publishError, 10, &bytes.Buffer{})
	assert.ErrorContains(t, err, "gave no address to follow the log publish aemerror of 2026-03-02")
	assert.False(t, errors.Is(err, context.Canceled))
}
