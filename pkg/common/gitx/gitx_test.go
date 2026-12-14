package gitx

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseLsRemote(t *testing.T) {
	output := "1111111111111111111111111111111111111111\trefs/heads/main\n2222222222222222222222222222222222222222\trefs/heads/main-old\n"
	assert.Equal(t, "1111111111111111111111111111111111111111", ParseLsRemote(output, "refs/heads/main"))
	assert.Equal(t, "", ParseLsRemote(output, "refs/heads/dev"))
	assert.Equal(t, "", ParseLsRemote("", "refs/heads/main"))
}

func TestParsePushRejection(t *testing.T) {
	cases := map[string]bool{
		"To https://git.example.com/repo\n!\tabc:refs/heads/main\t[rejected] (fetch first)\nDone\n":                      true,
		"To https://git.example.com/repo\n!\tabc:refs/heads/main\t[rejected] (non-fast-forward)\nDone\n":                 true,
		"To https://git.example.com/repo\n!\tabc:refs/heads/main\t[rejected] (stale info)\nDone\n":                       true,
		"To https://git.example.com/repo\n!\tabc:refs/heads/main\t[remote rejected] (pre-receive hook declined)\nDone\n": false,
		"To https://git.example.com/repo\n*\tabc:refs/heads/main\t[new branch]\nDone\n":                                  false,
		"": false,
	}
	for output, expected := range cases {
		rejected, _ := ParsePushRejection(output)
		assert.Equal(t, expected, rejected, output)
	}
}

func TestAskpassAnswer(t *testing.T) {
	env := map[string]string{AskpassEnv: "1", askpassUsernameEnv: "ci-user", askpassPasswordEnv: "s3cret"}
	getenv := func(key string) string { return env[key] }

	answer, ok := AskpassAnswer([]string{"aem", "Username for 'https://git.example.com': "}, getenv)
	assert.True(t, ok)
	assert.Equal(t, "ci-user", answer)

	answer, ok = AskpassAnswer([]string{"aem", "Password for 'https://ci-user@git.example.com': "}, getenv)
	assert.True(t, ok)
	assert.Equal(t, "s3cret", answer)

	_, ok = AskpassAnswer([]string{"aem", "Password: "}, func(string) string { return "" })
	assert.False(t, ok, "not started as git's askpass program")
}

func TestRemoteCredentials(t *testing.T) {
	remote := Git{}.Remote(Credentials{Username: "ci-user", Password: "s3cret"}, "/usr/bin/aem", true)
	assert.Equal(t, []string{"-c", "credential.helper="}, remote.Args, "given credentials replace credential helpers")
	assert.Contains(t, remote.Env, "GIT_ASKPASS=/usr/bin/aem")
	assert.Contains(t, remote.Env, "GIT_TERMINAL_PROMPT=0")
	assert.Equal(t, "password ***", Redact("password s3cret", remote.Secrets))

	helpers := Git{}.Remote(Credentials{}, "/usr/bin/aem", true)
	assert.Empty(t, helpers.Args, "git's own credential helpers answer")
	assert.NotContains(t, helpers.Env, "GIT_TERMINAL_PROMPT=0", "a terminal may prompt")
	assert.Contains(t, Git{}.Remote(Credentials{}, "/usr/bin/aem", false).Env, "GIT_TERMINAL_PROMPT=0", "outside a terminal git must not wait for input")
}

func TestWriteSnapshot(t *testing.T) {
	ctx := context.Background()
	git := testGit(t)
	repo := t.TempDir()
	run(t, git.With(repo), "init", "--quiet")
	write(t, repo, ".gitignore", "target/\n/modules/\n")
	write(t, repo, "pom.xml", "<project/>")
	write(t, repo, "bin/build.sh", "#!/bin/sh\n")
	require.NoError(t, os.Chmod(filepath.Join(repo, "bin/build.sh"), 0o755))
	write(t, repo, "target/app.jar", "built")
	commit(t, git.With(repo), "Initial import")
	write(t, repo, "notes.txt", "untracked, not ignored")

	module := filepath.Join(repo, "modules", "core")
	run(t, git.With(repo), "init", "--quiet", module)
	write(t, module, ".gitignore", "target/\n")
	write(t, module, "pom.xml", "<project/>")
	write(t, module, "target/core.jar", "built")
	write(t, module, "large.bin", lfsPointer+"\noid sha256:abc\nsize 1\n")
	commit(t, git.With(module), "Module")
	if runtime.GOOS != "windows" {
		require.NoError(t, os.Symlink("pom.xml", filepath.Join(repo, "link.xml")))
	}

	store := testStore(t, git)
	snapshot, err := store.WriteSnapshot(ctx, git, repo)
	require.NoError(t, err)

	files := treeFiles(t, store, snapshot.Tree)
	expected := []string{"100644 .gitignore", "100755 bin/build.sh", "100644 modules/core/.gitignore", "100644 modules/core/large.bin", "100644 modules/core/pom.xml", "100644 notes.txt", "100644 pom.xml"}
	if runtime.GOOS != "windows" {
		expected = append(expected, "120000 link.xml")
	}
	sort.Strings(expected)
	assert.Equal(t, expected, files, "ignored build output and '.git' are left out, the ignored nested clone is included by its own rules")
	assert.Equal(t, []string{"modules/core"}, snapshot.Nested)
	assert.Equal(t, []string{"modules/core/large.bin"}, snapshot.LFSPointers)
	require.NotNil(t, snapshot.Source)
	assert.Equal(t, "Initial import", snapshot.Source.Subject)
	assert.True(t, snapshot.Dirty, "untracked 'notes.txt'")
}

func TestWriteSnapshotOfCleanCheckoutEqualsHead(t *testing.T) {
	ctx := context.Background()
	git := testGit(t)
	repo := t.TempDir()
	run(t, git.With(repo), "init", "--quiet")
	write(t, repo, "app/pom.xml", "<project/>")
	write(t, repo, "app/src/a.txt", "a")
	write(t, repo, "README.md", "outside the published directory")
	commit(t, git.With(repo), "Import")

	store := testStore(t, git)
	snapshot, err := store.WriteSnapshot(ctx, git, filepath.Join(repo, "app"))
	require.NoError(t, err)
	head, err := git.With(repo).RevParse(ctx, "HEAD:app")
	require.NoError(t, err)
	assert.Equal(t, head, snapshot.Tree)
	assert.False(t, snapshot.Dirty)
	assert.Equal(t, 2, snapshot.Files)
}

func TestWriteSnapshotOutsideRepository(t *testing.T) {
	ctx := context.Background()
	git := testGit(t)
	dir := t.TempDir()
	write(t, dir, ".gitignore", "*.log\n")
	write(t, dir, "pom.xml", "<project/>")
	write(t, dir, "build.log", "noise")

	store := testStore(t, git)
	snapshot, err := store.WriteSnapshot(ctx, git, dir)
	require.NoError(t, err)
	assert.Equal(t, []string{"100644 .gitignore", "100644 pom.xml"}, treeFiles(t, store, snapshot.Tree))
	assert.Nil(t, snapshot.Source)
}

func TestWriteSnapshotRefusesEmptyOrMissingDirectory(t *testing.T) {
	ctx := context.Background()
	git := testGit(t)
	store := testStore(t, git)
	_, err := store.WriteSnapshot(ctx, git, t.TempDir())
	assert.ErrorContains(t, err, "has no files")
	_, err = store.WriteSnapshot(ctx, git, filepath.Join(t.TempDir(), "missing"))
	assert.ErrorContains(t, err, "does not exist")
}

func TestCommitTreeIsDeterministic(t *testing.T) {
	ctx := context.Background()
	git := testGit(t)
	dir := t.TempDir()
	write(t, dir, "pom.xml", "<project/>")
	store := testStore(t, git)
	run(t, store.Git, "config", "commit.gpgSign", "true") // signing configured by the user must not change the commit

	snapshot, err := store.WriteSnapshot(ctx, git, dir)
	require.NoError(t, err)
	who := Identity{Name: "Dev", Email: "dev@example.com", Date: "1700000000 +0100"}
	first, err := store.CommitTree(ctx, snapshot.Tree, "", "Release\n\nSource: abc\n", who, who)
	require.NoError(t, err)
	second, err := store.CommitTree(ctx, snapshot.Tree, "", "Release\n\nSource: abc\n", who, who)
	require.NoError(t, err)
	assert.Equal(t, first, second)
}

// testGit is git isolated from the user's and the system's configuration.
func testGit(t *testing.T) Git {
	t.Helper()
	home := t.TempDir()
	return Git{Env: []string{
		"HOME=" + home, "XDG_CONFIG_HOME=" + home, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
	}}
}

func testStore(t *testing.T, git Git) *Store {
	t.Helper()
	store, err := NewStore(context.Background(), git)
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func run(t *testing.T, git Git, args ...string) string {
	t.Helper()
	output, err := git.Run(context.Background(), args...)
	require.NoError(t, err)
	return output
}

func commit(t *testing.T, git Git, message string) {
	t.Helper()
	run(t, git, "add", "-A")
	run(t, git, "commit", "--quiet", "--no-gpg-sign", "-m", message)
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	file := filepath.Join(dir, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
	require.NoError(t, os.WriteFile(file, []byte(content), 0o644))
}

// treeFiles lists '<mode> <path>' of every file in a tree.
func treeFiles(t *testing.T, store *Store, tree string) []string {
	t.Helper()
	var files []string
	for _, line := range Lines(run(t, store.Git, "ls-tree", "-r", tree)) {
		info, name, _ := strings.Cut(line, "\t")
		files = append(files, strings.Fields(info)[0]+" "+name)
	}
	sort.Strings(files)
	return files
}
