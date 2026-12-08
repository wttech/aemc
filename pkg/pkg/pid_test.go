package pkg

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPIDRemotePath(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"aemc:cloud-test:1.0.0":                 "/etc/packages/aemc/cloud-test-1.0.0.zip",
		"day/cq60/product:cq-content:6.6.32":    "/etc/packages/day/cq60/product/cq-content-6.6.32.zip",
		"my_packages:unified-shell-integration": "/etc/packages/my_packages/unified-shell-integration.zip",
	}
	for pid, expected := range tests {
		parsed, err := ParsePID(pid)
		assert.NoError(t, err)
		assert.Equal(t, expected, parsed.RemotePath(), pid)
	}
}
