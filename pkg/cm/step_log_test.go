package cm

import (
	"context"
	"net/http"
	"net/http/httptest"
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
