package fmtx

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestQuote(t *testing.T) {
	assert.Equal(t, "'Prod Deploy'", Quote("Prod Deploy"))
	assert.Equal(t, `"Deploy to 'Production'"`, Quote("Deploy to 'Production'"))
}
