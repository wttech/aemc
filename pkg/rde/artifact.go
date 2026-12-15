// Package rde installs artifacts on an AEM Rapid Development Environment (RDE) and follows its updates and logs,
// through the RDE part of the AEM Developer Console API (pkg/devconsole), as Adobe's 'aio aem rde' plugin does.
package rde

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-resty/resty/v2"
	"github.com/samber/lo"
	"github.com/wttech/aemc/pkg/common/httpx"
	"github.com/wttech/aemc/pkg/common/pathx"
	"github.com/wttech/aemc/pkg/devconsole"
)

// Source is an artifact ready to upload: a file on disk, the name the RDE records and its type.
type Source struct {
	Path        string
	Name        string
	Type        string
	Size        int64
	ContentPath string // the path the RDE needs for some types
	temporary   string // a directory made for the source, removed by Close
}

// Close removes what preparing the source created, e.g. a downloaded file or a zip of a directory.
func (s *Source) Close() error {
	if s.temporary == "" {
		return nil
	}
	return os.RemoveAll(s.temporary)
}

// Names of the zip files made from directories, as Adobe's plugin names them.
const (
	dispatcherZip = "dispatcher.zip"
	frontendZip   = "frontend-pipeline.zip"
	envConfigZip  = "config.zip"
)

// Prepare makes an artifact at location ready to upload: a local file, a directory (zipped, for a dispatcher configuration, a
// frontend or an environment configuration) or an http(s) address (downloaded). The type is guessed from the content when kind is empty, as Adobe's plugin does.
func Prepare(location string, kind string, client *http.Client) (*Source, error) {
	if kind != "" && !lo.Contains(devconsole.ArtifactTypes(), kind) {
		return nil, fmt.Errorf("artifact type '%s' is not supported; use one of: %s", kind, strings.Join(devconsole.ArtifactTypes(), ", "))
	}
	source := &Source{}
	local := strings.TrimPrefix(location, "file://")
	if strings.HasPrefix(location, "https://") || strings.HasPrefix(location, "http://") {
		dir, err := os.MkdirTemp("", "aem-rde-")
		if err != nil {
			return nil, err
		}
		source.temporary = dir
		if local, err = download(location, dir, client); err != nil {
			_ = source.Close()
			return nil, err
		}
	}
	if err := source.resolve(local, kind); err != nil {
		_ = source.Close()
		return nil, err
	}
	return source, nil
}

func (s *Source) resolve(local, kind string) error {
	stat, err := os.Stat(local)
	if err != nil {
		return fmt.Errorf("artifact '%s' cannot be read: %w", local, err)
	}
	if stat.IsDir() {
		return s.zipDirectory(local, kind)
	}
	if kind == "" {
		if kind, err = guessType(local); err != nil {
			return err
		}
	}
	s.Path, s.Name, s.Type, s.Size = local, filepath.Base(local), kind, stat.Size()
	if kind == devconsole.ArtifactConfig {
		s.ContentPath = s.Name // the RDE takes the PID from it
	}
	return nil
}

// guessType tells the type of an artifact file from its extension and, for a zip, its entries.
func guessType(file string) (string, error) {
	switch strings.ToLower(filepath.Ext(file)) {
	case ".jar":
		return devconsole.ArtifactBundle, nil
	case ".json":
		return devconsole.ArtifactConfig, nil
	case ".zip":
		archive, err := zip.OpenReader(file)
		if err != nil {
			return "", fmt.Errorf("artifact '%s' is not a readable zip: %w", file, err)
		}
		defer func() { _ = archive.Close() }()
		has := func(name string) bool {
			return lo.ContainsBy(archive.File, func(f *zip.File) bool { return f.Name == name || strings.HasPrefix(f.Name, name) })
		}
		switch {
		case has("jcr_root/"):
			return devconsole.ArtifactContentPackage, nil
		case has("conf.dispatcher.d/"):
			return devconsole.ArtifactDispatcherConfig, nil
		case has("dist/") && has("package.json"):
			return devconsole.ArtifactFrontend, nil
		case lo.ContainsBy(archive.File, func(f *zip.File) bool { return isYAML(f.Name) }):
			return devconsole.ArtifactEnvConfig, nil
		}
	}
	return "", fmt.Errorf("type of artifact '%s' cannot be told from its content; name it with '--type' (%s)", file, strings.Join(devconsole.ArtifactTypes(), ", "))
}

// zipDirectory packs a dispatcher configuration or an environment configuration (the whole directory), or a frontend ('dist' and
// 'package.json').
func (s *Source) zipDirectory(dir, kind string) error {
	if kind == "" {
		switch {
		case pathx.Exists(filepath.Join(dir, "conf.dispatcher.d")):
			kind = devconsole.ArtifactDispatcherConfig
		case pathx.Exists(filepath.Join(dir, "dist")) && pathx.Exists(filepath.Join(dir, "package.json")):
			kind = devconsole.ArtifactFrontend
		case hasYAML(dir):
			kind = devconsole.ArtifactEnvConfig
		default:
			return fmt.Errorf("directory '%s' is neither a dispatcher configuration (with 'conf.dispatcher.d'), a built frontend (with 'dist' and 'package.json') nor an environment configuration (with YAML files); name its type with '--type'", dir)
		}
	}
	var name string
	var entries []string
	switch kind {
	case devconsole.ArtifactDispatcherConfig:
		name, entries = dispatcherZip, []string{"."}
	case devconsole.ArtifactFrontend:
		if !pathx.Exists(filepath.Join(dir, "dist")) || !pathx.Exists(filepath.Join(dir, "package.json")) {
			return fmt.Errorf("directory '%s' is not a built frontend: it needs 'dist' (run the build first) and 'package.json'", dir)
		}
		name, entries = frontendZip, []string{"dist", "package.json"}
	case devconsole.ArtifactEnvConfig:
		name, entries = envConfigZip, []string{"."}
	default:
		return fmt.Errorf("a directory is installed only as %s, %s or %s, not as %s", devconsole.ArtifactDispatcherConfig, devconsole.ArtifactFrontend, devconsole.ArtifactEnvConfig, kind)
	}
	if s.temporary == "" {
		temporary, err := os.MkdirTemp("", "aem-rde-")
		if err != nil {
			return err
		}
		s.temporary = temporary
	}
	target := filepath.Join(s.temporary, name)
	if err := zipEntries(dir, entries, target); err != nil {
		return fmt.Errorf("cannot zip directory '%s': %w", dir, err)
	}
	stat, err := os.Stat(target)
	if err != nil {
		return err
	}
	s.Path, s.Name, s.Type, s.Size = target, name, kind, stat.Size()
	return nil
}

// zipEntries writes the given files and directories under root into a zip, keeping symbolic links as links.
func zipEntries(root string, entries []string, target string) (err error) {
	out, err := os.Create(target)
	if err != nil {
		return err
	}
	defer func() { err = closeWith(err, out) }()
	writer := zip.NewWriter(out)
	defer func() { err = closeWith(err, writer) }()
	for _, entry := range entries {
		walkErr := filepath.WalkDir(filepath.Join(root, entry), func(file string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			relative, err := filepath.Rel(root, file)
			if err != nil || relative == "." {
				return err
			}
			return addZipEntry(writer, file, filepath.ToSlash(relative), d)
		})
		if walkErr != nil {
			return walkErr
		}
	}
	return nil
}

func addZipEntry(writer *zip.Writer, file, name string, d fs.DirEntry) error {
	info, err := d.Info()
	if err != nil {
		return err
	}
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = name
	switch {
	case d.IsDir():
		header.Name += "/"
		_, err = writer.CreateHeader(header)
		return err
	case d.Type()&fs.ModeSymlink != 0:
		link, err := os.Readlink(file)
		if err != nil {
			return err
		}
		w, err := writer.CreateHeader(header)
		if err != nil {
			return err
		}
		_, err = io.WriteString(w, filepath.ToSlash(link))
		return err
	default:
		header.Method = zip.Deflate
		w, err := writer.CreateHeader(header)
		if err != nil {
			return err
		}
		in, err := os.Open(file)
		if err != nil {
			return err
		}
		defer func() { _ = in.Close() }()
		_, err = io.Copy(w, in)
		return err
	}
}

// isYAML tells a configuration file of the config pipeline, such as 'cdn.yaml', by its extension.
func isYAML(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".yaml")
}

// hasYAML tells whether a directory holds a configuration file of the config pipeline anywhere below it.
func hasYAML(dir string) bool {
	found := false
	_ = filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && isYAML(d.Name()) {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// download saves an http(s) address into dir under the name of its last path segment.
func download(address, dir string, client *http.Client) (string, error) {
	name := httpx.FileNameFromURL(address)
	if name == "" {
		name = "artifact"
	}
	file := filepath.Join(dir, name)
	opts := httpx.DownloadOpts{URL: address, File: file}
	if client != nil {
		opts.Client = resty.NewWithClient(client).SetDoNotParseResponse(true)
	}
	if err := httpx.DownloadWithOpts(opts); err != nil {
		return "", err
	}
	return file, nil
}

func closeWith(err error, closer io.Closer) error {
	if closeErr := closer.Close(); err == nil {
		return closeErr
	}
	return err
}
