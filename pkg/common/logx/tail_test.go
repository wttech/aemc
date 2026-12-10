package logx

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func isEntryStart(line string) bool {
	return strings.HasPrefix(line, "#")
}

func tailOf(maxLines int, lines ...string) *Tail {
	tail := NewTail(maxLines, isEntryStart)
	for _, line := range lines {
		tail.Add(line)
	}
	return tail
}

func TestTailKeepsAllThatFits(t *testing.T) {
	tail := tailOf(5, "#1", "  at a", "#2")
	assert.Equal(t, []string{"#1", "  at a", "#2"}, tail.Lines())
	assert.Equal(t, 0, tail.Cut())
}

func TestTailDropsWholeEntriesFromStart(t *testing.T) {
	tail := tailOf(4, "#1", "#2", "  at a", "  at b", "#3", "  at c")
	assert.Equal(t, []string{"#3", "  at c"}, tail.Lines())
	assert.Equal(t, 4, tail.Cut())
}

func TestTailKeepsStartOfEntryLongerThanLimit(t *testing.T) {
	tail := tailOf(3, "#1", "#2", "  at a", "  at b", "  at c", "  at d")
	assert.Equal(t, []string{"#2", "  at a", "  at b"}, tail.Lines())
	assert.Equal(t, 3, tail.Cut())
}

func TestTailReplacesLongEntryWithNextOne(t *testing.T) {
	tail := tailOf(3, "#1", "  at a", "  at b", "  at c", "#2")
	assert.Equal(t, []string{"#2"}, tail.Lines())
	assert.Equal(t, 4, tail.Cut())
}

func TestTailTreatsLeadingContinuationAsEntry(t *testing.T) {
	tail := tailOf(5, "  at a", "#1")
	assert.Equal(t, []string{"  at a", "#1"}, tail.Lines())
}

func TestTailEmpty(t *testing.T) {
	tail := tailOf(5)
	assert.Empty(t, tail.Lines())
	assert.Equal(t, 0, tail.Cut())
}
