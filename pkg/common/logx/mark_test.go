package logx

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadSinceGrownFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "error.log")
	writeFile(t, file, "before 1\nbefore 2\n")
	mark, err := MarkFile(file)
	require.NoError(t, err)
	appendFile(t, file, "during 1\nduring 2")

	lines, complete := readSince(t, mark)
	assert.Equal(t, []string{"during 1", "during 2"}, lines)
	assert.True(t, complete)
}

func TestReadSinceUnchangedFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "error.log")
	writeFile(t, file, "before\n")
	mark, err := MarkFile(file)
	require.NoError(t, err)

	lines, complete := readSince(t, mark)
	assert.Empty(t, lines)
	assert.True(t, complete)
}

func TestReadSinceCrlfLines(t *testing.T) {
	file := filepath.Join(t.TempDir(), "error.log")
	writeFile(t, file, "")
	mark, err := MarkFile(file)
	require.NoError(t, err)
	appendFile(t, file, "during 1\r\nduring 2\r\n")

	lines, _ := readSince(t, mark)
	assert.Equal(t, []string{"during 1", "during 2"}, lines)
}

func TestReadSinceRotatedFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "error.log")
	writeFile(t, file, "before\n")
	writeFile(t, file+".2026-12-08", "older\n")
	mark, err := MarkFile(file)
	require.NoError(t, err)
	appendFile(t, file, "during 1\n")
	require.NoError(t, os.Rename(file, file+".2026-12-09"))
	writeFile(t, file, "during 2\n")

	lines, complete := readSince(t, mark)
	assert.Equal(t, []string{"during 1", "during 2"}, lines)
	assert.True(t, complete)
}

func TestReadSinceRotatedFileGone(t *testing.T) {
	file := filepath.Join(t.TempDir(), "error.log")
	writeFile(t, file, "before\n")
	mark, err := MarkFile(file)
	require.NoError(t, err)
	// Moved away rather than deleted: a deleted file's inode may be reused by the new file, see Mark.
	require.NoError(t, os.Rename(file, filepath.Join(t.TempDir(), "error.log.archived")))
	writeFile(t, file, "during 2\n")

	lines, complete := readSince(t, mark)
	assert.Equal(t, []string{"during 2"}, lines)
	assert.False(t, complete)
}

func TestReadSinceTruncatedFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "error.log")
	writeFile(t, file, "before 1\nbefore 2\n")
	mark, err := MarkFile(file)
	require.NoError(t, err)
	require.NoError(t, os.Truncate(file, 0))
	appendFile(t, file, "during\n")

	lines, complete := readSince(t, mark)
	assert.Equal(t, []string{"during"}, lines)
	assert.False(t, complete)
}

func TestReadSinceFileCreatedLater(t *testing.T) {
	file := filepath.Join(t.TempDir(), "error.log")
	mark, err := MarkFile(file)
	require.NoError(t, err)
	assert.False(t, mark.Exists())
	writeFile(t, file, "during\n")

	lines, complete := readSince(t, mark)
	assert.Equal(t, []string{"during"}, lines)
	assert.True(t, complete)
}

func TestReadSinceFileStillMissing(t *testing.T) {
	mark, err := MarkFile(filepath.Join(t.TempDir(), "error.log"))
	require.NoError(t, err)

	lines, complete := readSince(t, mark)
	assert.Empty(t, lines)
	assert.True(t, complete)
}

func readSince(t *testing.T, mark Mark) ([]string, bool) {
	t.Helper()
	var lines []string
	complete, err := ReadSince(mark, func(line string) { lines = append(lines, line) })
	require.NoError(t, err)
	return lines, complete
}

func writeFile(t *testing.T, file, text string) {
	t.Helper()
	require.NoError(t, os.WriteFile(file, []byte(text), 0o644))
}

func appendFile(t *testing.T, file, text string) {
	t.Helper()
	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0o644)
	require.NoError(t, err)
	_, err = f.WriteString(text)
	require.NoError(t, err)
	require.NoError(t, f.Close())
}
