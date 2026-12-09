package cm

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLogReaderTail(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("one\ntwo\nthree\n"))
	}))
	defer server.Close()

	tail, err := NewLogReader(time.Minute, time.Millisecond).Tail(context.Background(), server.URL+"/log?sig=secret", 2)
	require.NoError(t, err)
	assert.Equal(t, []string{"two", "three"}, tail)
}

func TestLogReaderHidesAddress(t *testing.T) {
	_, err := NewLogReader(time.Minute, time.Millisecond).Tail(context.Background(), "http://127.0.0.1:1/log?sig=secret", 2)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "secret", "the signed address grants access to the log")
}

func TestRedactSignedAddresses(t *testing.T) {
	assert.Equal(t, `{"redirect": "<redacted>", "x": 1}`, RedactSignedAddresses(`{"redirect": "https://logs.blob.core.windows.net/a.log?sig=secret", "x": 1}`))
}

func TestLogReaderFollow(t *testing.T) {
	var reads, refused int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reads++
		switch {
		case r.URL.Query().Get("sig") == "old" && reads > 1:
			refused++
			w.WriteHeader(http.StatusForbidden)
		case reads == 1:
			w.WriteHeader(http.StatusNotFound) // not written yet
		default:
			_, _ = w.Write([]byte("one\ntwo\n")) // the range is ignored
		}
	}))
	defer server.Close()
	addresses := []string{server.URL + "/log?sig=old", server.URL + "/log?sig=new"}
	address := func(context.Context) (string, error) {
		next := addresses[0]
		addresses = addresses[1:]
		return next, nil
	}
	states := []bool{true, true, true, false}
	running := func(context.Context) (bool, error) {
		state := states[0]
		states = states[1:]
		return state, nil
	}
	var out bytes.Buffer

	copied, err := NewLogReader(time.Minute, time.Millisecond).Follow(context.Background(), address, &out, running)
	require.NoError(t, err)
	assert.Equal(t, 1, refused, "an expired address is renewed")
	assert.Equal(t, "one\ntwo\n", out.String(), "a log served whole again is not copied twice")
	assert.Equal(t, int64(8), copied)
}

func TestLogReaderTailCutsLongLines(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", 2*1024*1024) + "\nlast\n"))
	}))
	defer server.Close()

	tail, err := NewLogReader(time.Minute, time.Millisecond).Tail(context.Background(), server.URL, 2)
	require.NoError(t, err)
	assert.Len(t, tail[0], maxLineLength)
	assert.Equal(t, "last", tail[1])
}
