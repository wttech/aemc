package gitx

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Store is a temporary bare repository holding the objects of a snapshot and what is fetched for it,
// so the checkout a snapshot is taken from is never written to.
type Store struct {
	Git Git
	Dir string
}

// NewStore creates a store in a new temporary directory; Close removes it.
func NewStore(ctx context.Context, git Git) (*Store, error) {
	dir, err := os.MkdirTemp("", "aemc-git-")
	if err != nil {
		return nil, fmt.Errorf("cannot create a temporary git repository: %w", err)
	}
	store := &Store{Git: git.With(dir, "GIT_DIR="+dir), Dir: dir}
	if _, err := store.Git.Run(ctx, "init", "--quiet", "--bare"); err != nil {
		_ = store.Close()
		return nil, err
	}
	return store, nil
}

// Close removes the store.
func (s *Store) Close() error {
	return os.RemoveAll(s.Dir)
}

// Snapshot is a directory written as a git tree.
type Snapshot struct {
	Tree  string
	Files int
	// Source is the last commit of the repository the directory is in; nil outside a repository or before its first commit.
	Source *Commit
	// Dirty tells that the directory differs from Source: changed, added or removed files.
	Dirty bool
	// Nested are the git checkouts inside the directory (clones, submodules) whose files were included as plain files.
	Nested []string
	// Gitlinks are submodules without a checkout, kept as references to their commits.
	Gitlinks []string
	// LFSPointers are files holding Git LFS pointers instead of their content.
	LFSPointers []string
}

// Commit is a commit the snapshot was taken from.
type Commit struct {
	SHA       string
	Subject   string
	Author    Identity
	Committer Identity
}

// Identity is who made a commit and when; Date is in git's raw format, '<unix seconds> <zone>'.
type Identity struct {
	Name  string
	Email string
	Date  string
}

func (i Identity) complete() bool {
	return i.Name != "" && i.Email != "" && i.Date != ""
}

type snapshotEntry struct {
	path   string // in the tree, '/'-separated
	abs    string
	mode   string
	sha    string // set for gitlinks up front
	target string // of a symbolic link
}

// WriteSnapshot writes a directory as it is on disk into the store and returns its tree.
// Each git checkout under the directory (the repository holding it, nested clones even when ignored, submodules) contributes
// what it tracks or would track: its tracked files and untracked ones its ignore rules let through. '.git' is never included,
// so nested checkouts become plain files. A directory outside any repository is read with its own '.gitignore' files.
func (s *Store) WriteSnapshot(ctx context.Context, source Git, dir string) (*Snapshot, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("directory '%s' does not exist", dir)
	}
	snapshot := &Snapshot{}
	inRepo := true
	if _, err := source.With(dir).Run(ctx, "rev-parse", "--show-toplevel"); err != nil {
		var gitErr *Error
		if !errors.As(err, &gitErr) {
			return nil, err
		}
		inRepo = false
	}
	lister := source.With(dir)
	if inRepo {
		if snapshot.Source, err = sourceCommit(ctx, lister); err != nil {
			return nil, err
		}
		status, err := lister.Run(ctx, "status", "--porcelain", "-z", "--untracked-files=normal", "--", ".")
		if err != nil {
			return nil, err
		}
		snapshot.Dirty = status != ""
	} else {
		lister = source.With(dir, "GIT_DIR="+s.Dir, "GIT_WORK_TREE="+dir)
	}
	var entries []snapshotEntry
	if err := collect(ctx, source, lister, dir, "", snapshot, &entries); err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("directory '%s' has no files to publish", dir)
	}
	if err := s.hash(ctx, entries); err != nil {
		return nil, err
	}
	tree, err := s.writeTree(ctx, entries)
	if err != nil {
		return nil, err
	}
	snapshot.Tree = tree
	for _, e := range entries {
		if e.mode != modeGitlink {
			snapshot.Files++
		}
	}
	return snapshot, nil
}

const (
	modeFile       = "100644"
	modeExecutable = "100755"
	modeSymlink    = "120000"
	modeGitlink    = "160000"
	lfsPointer     = "version https://git-lfs.github.com/spec/v1"
)

// collect lists the files of one checkout root (prefix ” is the snapshot directory itself) and then of each checkout nested in it.
func collect(ctx context.Context, source, lister Git, root, prefix string, snapshot *Snapshot, entries *[]snapshotEntry) error {
	tracked, err := lister.Run(ctx, "ls-files", "-z", "--stage")
	if err != nil {
		return err
	}
	var paths []string
	for _, field := range Fields(tracked) {
		info, name, ok := strings.Cut(field, "\t")
		parts := strings.Fields(info)
		if !ok || len(parts) < 2 {
			continue
		}
		if parts[0] == modeGitlink {
			if !isCheckout(filepath.Join(root, filepath.FromSlash(name))) {
				*entries = append(*entries, snapshotEntry{path: path.Join(prefix, name), mode: modeGitlink, sha: parts[1]})
				snapshot.Gitlinks = append(snapshot.Gitlinks, path.Join(prefix, name))
			}
			continue // a checked out submodule is found as a nested checkout below
		}
		paths = append(paths, name)
	}
	untracked, err := lister.Run(ctx, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return err
	}
	for _, name := range Fields(untracked) {
		if !strings.HasSuffix(name, "/") { // a nested checkout is listed as a directory and found below
			paths = append(paths, name)
		}
	}
	for _, name := range paths {
		entry, ok, err := fileEntry(root, prefix, name)
		if err != nil {
			return err
		}
		if !ok {
			continue // removed from the work tree
		}
		if entry.mode != modeSymlink && isLFSPointer(entry.abs) {
			snapshot.LFSPointers = append(snapshot.LFSPointers, entry.path)
		}
		*entries = append(*entries, entry)
	}
	nested, err := nestedCheckouts(root)
	if err != nil {
		return err
	}
	for _, sub := range nested {
		rel, err := filepath.Rel(root, sub)
		if err != nil {
			return err
		}
		subPrefix := path.Join(prefix, filepath.ToSlash(rel))
		snapshot.Nested = append(snapshot.Nested, subPrefix)
		if err := collect(ctx, source, source.With(sub), sub, subPrefix, snapshot, entries); err != nil {
			return err
		}
	}
	return nil
}

func fileEntry(root, prefix, name string) (snapshotEntry, bool, error) {
	abs := filepath.Join(root, filepath.FromSlash(name))
	info, err := os.Lstat(abs)
	if errors.Is(err, fs.ErrNotExist) {
		return snapshotEntry{}, false, nil
	}
	if err != nil {
		return snapshotEntry{}, false, err
	}
	entry := snapshotEntry{path: path.Join(prefix, name), abs: abs, mode: modeFile}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(abs)
		if err != nil {
			return snapshotEntry{}, false, err
		}
		entry.mode, entry.target = modeSymlink, filepath.ToSlash(target)
	case info.IsDir():
		return snapshotEntry{}, false, nil
	case info.Mode()&0o111 != 0:
		entry.mode = modeExecutable
	}
	return entry, true, nil
}

// nestedCheckouts finds the git checkouts below root, not descending into them, so each is listed by its own rules.
func nestedCheckouts(root string) ([]string, error) {
	var found []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() || p == root {
			return nil
		}
		if d.Name() == ".git" {
			return filepath.SkipDir
		}
		if isCheckout(p) {
			found = append(found, p)
			return filepath.SkipDir
		}
		return nil
	})
	return found, err
}

// isCheckout tells whether a directory is the root of a git checkout: '.git' is a directory, or a file for a submodule or worktree.
func isCheckout(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, ".git"))
	return err == nil
}

func isLFSPointer(file string) bool {
	info, err := os.Stat(file)
	if err != nil || info.Size() > 1024 {
		return false
	}
	data, err := os.ReadFile(file)
	return err == nil && strings.HasPrefix(string(data), lfsPointer)
}

// hash writes the content of the files into the store, as they are on disk (no git filters).
func (s *Store) hash(ctx context.Context, entries []snapshotEntry) error {
	var files []int
	var input strings.Builder
	for i, e := range entries {
		switch e.mode {
		case modeGitlink:
		case modeSymlink:
			output, err := s.Git.RunInput(ctx, strings.NewReader(e.target), "hash-object", "-w", "--stdin")
			if err != nil {
				return err
			}
			entries[i].sha = strings.TrimSpace(output)
		default:
			files = append(files, i)
			input.WriteString(e.abs + "\n")
		}
	}
	if len(files) == 0 {
		return nil
	}
	output, err := s.Git.RunInput(ctx, strings.NewReader(input.String()), "hash-object", "-w", "--no-filters", "--stdin-paths")
	if err != nil {
		return err
	}
	shas := Lines(output)
	if len(shas) != len(files) {
		return fmt.Errorf("git hash-object returned %d object names for %d files", len(shas), len(files))
	}
	for n, i := range files {
		entries[i].sha = shas[n]
	}
	return nil
}

func (s *Store) writeTree(ctx context.Context, entries []snapshotEntry) (string, error) {
	sort.Slice(entries, func(i, j int) bool { return entries[i].path < entries[j].path })
	var input strings.Builder
	for _, e := range entries {
		fmt.Fprintf(&input, "%s %s\t%s\x00", e.mode, e.sha, e.path)
	}
	index := s.Git.With(s.Dir, "GIT_INDEX_FILE="+filepath.Join(s.Dir, "snapshot.index"))
	if _, err := index.RunInput(ctx, strings.NewReader(input.String()), "update-index", "--add", "-z", "--index-info"); err != nil {
		return "", err
	}
	output, err := index.Run(ctx, "write-tree")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(output), nil
}

// sourceCommit reads the last commit of the repository; nil before its first commit.
func sourceCommit(ctx context.Context, repo Git) (*Commit, error) {
	if _, err := repo.RevParse(ctx, "HEAD^{commit}"); err != nil {
		return nil, nil
	}
	output, err := repo.Run(ctx, "log", "-1", "--encoding=UTF-8", "--date=raw", "--format=%H%x00%s%x00%an%x00%ae%x00%ad%x00%cn%x00%ce%x00%cd", "HEAD")
	if err != nil {
		return nil, err
	}
	fields := strings.Split(strings.TrimRight(output, "\n"), "\x00")
	if len(fields) != 8 {
		return nil, fmt.Errorf("cannot read the last commit of the repository")
	}
	return &Commit{
		SHA:       fields[0],
		Subject:   fields[1],
		Author:    Identity{Name: fields[2], Email: fields[3], Date: fields[4]},
		Committer: Identity{Name: fields[5], Email: fields[6], Date: fields[7]},
	}, nil
}

// CommitTree writes a commit of a tree into the store, with an optional parent. Signing is off and the encoding is fixed,
// so the same tree, parent, message and identities always give the same commit.
func (s *Store) CommitTree(ctx context.Context, tree, parent, message string, author, committer Identity) (string, error) {
	if !author.complete() || !committer.complete() {
		return "", fmt.Errorf("commit identity is incomplete")
	}
	args := []string{"-c", "i18n.commitEncoding=UTF-8", "commit-tree", "--no-gpg-sign", tree}
	if parent != "" {
		args = append(args, "-p", parent)
	}
	args = append(args, "-F", "-")
	git := s.Git.With(s.Dir,
		"GIT_AUTHOR_NAME="+author.Name, "GIT_AUTHOR_EMAIL="+author.Email, "GIT_AUTHOR_DATE="+author.Date,
		"GIT_COMMITTER_NAME="+committer.Name, "GIT_COMMITTER_EMAIL="+committer.Email, "GIT_COMMITTER_DATE="+committer.Date,
	)
	output, err := git.RunInput(ctx, strings.NewReader(message), args...)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(output), nil
}

// TreeOf is the tree of a commit in the store.
func (s *Store) TreeOf(ctx context.Context, commit string) (string, error) {
	return s.Git.RevParse(ctx, commit+"^{tree}")
}
