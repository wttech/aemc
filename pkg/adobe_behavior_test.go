package pkg_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	behaviorEntry  = regexp.MustCompile("(?m)^### `([a-z0-9-]+)`$")
	behaviorTests  = regexp.MustCompile("(?m)^- Tests: (.+)$")
	behaviorTest   = regexp.MustCompile("`(Test\\w+)`")
	behaviorMarker = regexp.MustCompile(`Adobe behavior ([a-z0-9-]+)`)
	testFunc       = regexp.MustCompile(`(?m)^func (Test\w+)\(`)
)

// TestAdobeBehaviorRegister keeps docs/adobe-behavior.md and the code in step, so handling of an Adobe behavior
// is not removed unnoticed: every entry is marked in the code and names tests that exist, and every marker has an entry.
func TestAdobeBehaviorRegister(t *testing.T) {
	t.Parallel()
	doc, err := os.ReadFile(filepath.Join("..", "docs", "adobe-behavior.md"))
	require.NoError(t, err)
	entries := map[string][]string{}
	for _, section := range strings.Split(string(doc), "\n### ")[1:] {
		match := behaviorEntry.FindStringSubmatch("### " + section)
		require.NotNil(t, match, "entry heading '### `<id>`': %.40s", section)
		assert.NotContains(t, entries, match[1], "entry '%s' is listed once", match[1])
		tests := behaviorTests.FindStringSubmatch(section)
		require.NotNil(t, tests, "entry '%s' names its tests", match[1])
		for _, test := range behaviorTest.FindAllStringSubmatch(tests[1], -1) {
			entries[match[1]] = append(entries[match[1]], test[1])
		}
		assert.NotEmpty(t, entries[match[1]], "entry '%s' names at least one test", match[1])
	}
	require.NotEmpty(t, entries)

	markers, tests := map[string][]string{}, map[string]bool{}
	require.NoError(t, filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (strings.HasPrefix(d.Name(), ".") && path != ".." || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.HasSuffix(path, "_test.go") {
			for _, test := range testFunc.FindAllStringSubmatch(string(source), -1) {
				tests[test[1]] = true
			}
			return nil
		}
		for _, marker := range behaviorMarker.FindAllStringSubmatch(string(source), -1) {
			markers[marker[1]] = append(markers[marker[1]], path)
		}
		return nil
	}))

	for id, named := range entries {
		assert.Contains(t, markers, id, "entry '%s' is marked 'Adobe behavior %s' where the code handles it", id, id)
		for _, test := range named {
			assert.Contains(t, tests, test, "test '%s' of entry '%s' exists", test, id)
		}
	}
	for id, paths := range markers {
		assert.Contains(t, entries, id, "marker 'Adobe behavior %s' in %v has an entry in docs/adobe-behavior.md", id, paths)
	}
}
