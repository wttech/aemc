// Package logx reads what a running program appends to its log file.
package logx

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Mark is the position in a log file up to which it was written at some moment. It keeps the file's identity, so
// that a file rotated since (renamed and replaced by a new one) is told apart from one that grew, the way log
// shippers track files by inode and offset. Like them, it cannot tell a file deleted and recreated whose new file
// got the old inode back from one that grew; log rotation renames files, which keeps their inodes taken.
type Mark struct {
	File string
	Size int64
	info os.FileInfo
}

// MarkFile marks how far the file is written now; a missing file is marked empty, as everything in it will be new.
func MarkFile(file string) (Mark, error) {
	info, err := os.Stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return Mark{File: file}, nil
	}
	if err != nil {
		return Mark{}, err
	}
	// On Windows the file identity is read lazily by path; reading it now keeps it from following a later rename.
	os.SameFile(info, info)
	return Mark{File: file, Size: info.Size(), info: info}, nil
}

// Exists tells whether the file existed when marked.
func (m Mark) Exists() bool {
	return m.info != nil
}

// ReadSince passes every line written to the file after the mark to onLine. When the file was rotated since, the
// rest of the rotated file (a sibling named after the file, such as 'error.log.2026-12-09') is read first. It is not
// complete when lines written in between could not be read: the rotated file is gone or the file was truncated.
func ReadSince(mark Mark, onLine func(string)) (complete bool, err error) {
	current, err := os.Stat(mark.File)
	if errors.Is(err, fs.ErrNotExist) {
		current = nil
	} else if err != nil {
		return false, err
	}
	if !mark.Exists() {
		if current == nil {
			return true, nil
		}
		return true, readLines(mark.File, 0, onLine)
	}
	if current != nil && os.SameFile(mark.info, current) {
		if current.Size() < mark.Size {
			return false, readLines(mark.File, 0, onLine)
		}
		return true, readLines(mark.File, mark.Size, onLine)
	}
	rotated, err := findRotated(mark)
	if err != nil {
		return false, err
	}
	if rotated != "" {
		if err := readLines(rotated, mark.Size, onLine); err != nil {
			return false, err
		}
	}
	if current != nil {
		if err := readLines(mark.File, 0, onLine); err != nil {
			return false, err
		}
	}
	return rotated != "", nil
}

// findRotated is the sibling of the marked file that is the marked file itself, renamed; "" when there is none.
// Siblings are listed rather than globbed, as glob patterns have no portable escaping for the path.
func findRotated(mark Mark) (string, error) {
	dir, name := filepath.Split(mark.File)
	entries, err := os.ReadDir(filepath.Clean(dir))
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), name+".") {
			continue
		}
		candidate := filepath.Join(dir, entry.Name())
		info, err := os.Stat(candidate)
		if err != nil {
			continue
		}
		if os.SameFile(mark.info, info) {
			return candidate, nil
		}
	}
	return "", nil
}

// readLines passes the lines of a file from an offset to its end, without line terminators; a last line without one counts too.
func readLines(file string, offset int64, onLine func(string)) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return fmt.Errorf("cannot seek file '%s' to offset %d: %w", file, offset, err)
	}
	reader := bufio.NewReader(f)
	for {
		line, err := reader.ReadString('\n')
		if line != "" {
			onLine(strings.TrimRight(line, "\r\n"))
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("cannot read file '%s': %w", file, err)
		}
	}
}
