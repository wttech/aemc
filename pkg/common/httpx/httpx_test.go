package httpx

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestRetryAfter(t *testing.T) {
	t.Parallel()
	for value, expected := range map[string]time.Duration{"30": 30 * time.Second, " 30 ": 30 * time.Second, "0": 0} {
		wait, ok := RetryAfter(value)
		assert.True(t, ok, value)
		assert.Equal(t, expected, wait, value)
	}
	for _, value := range []string{"", "-5", "Wed, 21 Oct 2026 07:28:00 GMT"} {
		_, ok := RetryAfter(value)
		assert.False(t, ok, "%q falls back to the caller's wait", value)
	}
}
