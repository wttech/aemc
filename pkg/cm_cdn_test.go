package pkg_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCloudManagerCDNURL(t *testing.T) {
	t.Parallel()
	manager := newFakeCloudManager(t, nil).aem(t).CloudManager()
	url, err := manager.CDNURL(context.Background(), "", "acme-dev", "preview")
	require.NoError(t, err)
	assert.Equal(t, "https://preview-p1-e100.adobeaemcloud.com", url)
	_, err = manager.CDNURL(context.Background(), "", "acme-dev", "author")
	assert.ErrorContains(t, err, "unknown")
}
