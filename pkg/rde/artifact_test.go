package rde

import (
	"archive/zip"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wttech/aemc/pkg/devconsole"
)

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		file := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
		require.NoError(t, os.WriteFile(file, []byte(content), 0o644))
	}
}

func writeZip(t *testing.T, file string, entries ...string) {
	t.Helper()
	out, err := os.Create(file)
	require.NoError(t, err)
	writer := zip.NewWriter(out)
	for _, entry := range entries {
		_, err := writer.Create(entry)
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
	require.NoError(t, out.Close())
}

func zipNames(t *testing.T, file string) []string {
	t.Helper()
	archive, err := zip.OpenReader(file)
	require.NoError(t, err)
	defer func() { _ = archive.Close() }()
	var names []string
	for _, f := range archive.File {
		names = append(names, f.Name)
	}
	sort.Strings(names)
	return names
}

func TestPrepareTellsTypes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeZip(t, filepath.Join(dir, "content.zip"), "META-INF/vault/properties.xml", "jcr_root/content/acme/.content.xml")
	writeZip(t, filepath.Join(dir, "dispatcher.zip"), "conf.dispatcher.d/available_farms/default.farm")
	writeZip(t, filepath.Join(dir, "site.zip"), "dist/site.js", "package.json")
	writeZip(t, filepath.Join(dir, "config.zip"), "cdn.yaml", "api.yaml")
	writeZip(t, filepath.Join(dir, "other.zip"), "readme.txt")
	writeFiles(t, dir, map[string]string{"core.jar": "jar", "com.acme.Service.cfg.json": "{}", "notes.txt": "?"})

	for file, expected := range map[string]string{
		"content.zip":    devconsole.ArtifactContentPackage,
		"dispatcher.zip": devconsole.ArtifactDispatcherConfig,
		"site.zip":       devconsole.ArtifactFrontend,
		"config.zip":     devconsole.ArtifactEnvConfig,
		"core.jar":       devconsole.ArtifactBundle,
	} {
		source, err := Prepare(filepath.Join(dir, file), "", "", nil)
		require.NoError(t, err, file)
		assert.Equal(t, expected, source.Type, file)
		assert.Empty(t, source.ContentPath, file)
	}
	config, err := Prepare("file://"+filepath.Join(dir, "com.acme.Service.cfg.json"), "", "", nil)
	require.NoError(t, err)
	assert.Equal(t, devconsole.ArtifactConfig, config.Type)
	assert.Equal(t, "com.acme.Service.cfg.json", config.ContentPath, "the RDE takes the PID from it")

	for _, file := range []string{"other.zip", "notes.txt"} {
		_, err := Prepare(filepath.Join(dir, file), "", "", nil)
		assert.ErrorContains(t, err, "name it with '--type'", file)
	}
	named, err := Prepare(filepath.Join(dir, "other.zip"), devconsole.ArtifactContentPackage, "", nil)
	require.NoError(t, err)
	assert.Equal(t, devconsole.ArtifactContentPackage, named.Type)
	added, err := Prepare(filepath.Join(dir, "core.jar"), "content-blob", "", nil)
	require.NoError(t, err, "a type Adobe adds is sent as given")
	assert.Equal(t, "content-blob", added.Type)
}

func TestPrepareZipsDirectories(t *testing.T) {
	t.Parallel()
	dispatcher := t.TempDir()
	writeFiles(t, dispatcher, map[string]string{"conf.d/available_vhosts/default.vhost": "x", "conf.dispatcher.d/available_farms/default.farm": "y", "opt-in/USE_SOURCES_DIRECTLY": ""})
	require.NoError(t, os.Symlink("../available_farms/default.farm", filepath.Join(dispatcher, "conf.dispatcher.d", "enabled_farms")))

	source, err := Prepare(dispatcher, "", "", nil)
	require.NoError(t, err)
	assert.Equal(t, devconsole.ArtifactDispatcherConfig, source.Type)
	assert.Equal(t, "dispatcher.zip", source.Name)
	assert.Contains(t, zipNames(t, source.Path), "conf.dispatcher.d/enabled_farms", "a link stays a link")
	assert.Contains(t, zipNames(t, source.Path), "opt-in/USE_SOURCES_DIRECTLY")
	zipped := source.Path
	require.NoError(t, source.Close())
	assert.NoFileExists(t, zipped, "removed on close")

	frontend := t.TempDir()
	writeFiles(t, frontend, map[string]string{"dist/site.js": "js", "package.json": "{}", "src/site.ts": "ts", "node_modules/x/index.js": "x"})
	source, err = Prepare(frontend, "", "", nil)
	require.NoError(t, err)
	defer func() { _ = source.Close() }()
	assert.Equal(t, devconsole.ArtifactFrontend, source.Type)
	assert.Equal(t, []string{"dist/", "dist/site.js", "package.json"}, zipNames(t, source.Path), "only what the frontend pipeline serves")

	config := t.TempDir()
	writeFiles(t, config, map[string]string{"api.yaml": "kind: API", "rde/cdn.yaml": "kind: CDN"})
	source, err = Prepare(config, "", "", nil)
	require.NoError(t, err)
	defer func() { _ = source.Close() }()
	assert.Equal(t, devconsole.ArtifactEnvConfig, source.Type)
	assert.Equal(t, "config.zip", source.Name)
	assert.Equal(t, []string{"api.yaml", "rde/", "rde/cdn.yaml"}, zipNames(t, source.Path), "the files at the root, as the config pipeline reads them")

	_, err = Prepare(t.TempDir(), "", "", nil)
	assert.ErrorContains(t, err, "neither a dispatcher configuration")
	_, err = Prepare(frontend, devconsole.ArtifactBundle, "", nil)
	assert.ErrorContains(t, err, "a directory is installed only as")
}

func TestPrepareDownloads(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/releases/core-1.0.0.jar" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte("jar"))
	}))
	t.Cleanup(server.Close)

	source, err := Prepare(server.URL+"/releases/core-1.0.0.jar?token=x", "", "", server.Client())
	require.NoError(t, err)
	assert.Equal(t, devconsole.ArtifactBundle, source.Type)
	assert.Equal(t, "core-1.0.0.jar", source.Name)
	assert.Equal(t, int64(3), source.Size)
	downloaded := source.Path
	require.NoError(t, source.Close())
	assert.NoFileExists(t, downloaded)

	_, err = Prepare(server.URL+"/missing.jar", "", "", server.Client())
	assert.ErrorContains(t, err, "404")
}

func TestPrepareContent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"jcr_root/content/acme/logo.png":                       "png",
		"jcr_root/content/acme/page/.content.xml":              "<jcr:root/>",
		"jcr_root/content/acme/page/_jcr_content/.content.xml": "<jcr:root/>",
		"jcr_root/content/acme/footer.xml":                     "<jcr:root/>",
		"jcr_root/apps/acme/config/com.acme.Service.cfg.json":  "{}",
		"notes.txt": "notes",
	})
	for file, expected := range map[string][2]string{
		"jcr_root/content/acme/logo.png":                       {devconsole.ArtifactContentFile, "/content/acme/logo.png"},
		"jcr_root/content/acme/page/.content.xml":              {devconsole.ArtifactContentXML, "/content/acme/page"},
		"jcr_root/content/acme/page/_jcr_content/.content.xml": {devconsole.ArtifactContentXML, "/content/acme/page/_jcr_content"},
		"jcr_root/content/acme/footer.xml":                     {devconsole.ArtifactContentXML, "/content/acme/footer"},
		"jcr_root/apps/acme/config/com.acme.Service.cfg.json":  {devconsole.ArtifactConfig, "com.acme.Service.cfg.json"},
	} {
		source, err := Prepare(filepath.Join(dir, file), "", "", nil)
		require.NoError(t, err, file)
		assert.Equal(t, expected[0], source.Type, file)
		assert.Equal(t, expected[1], source.ContentPath, file)
	}

	given, err := Prepare(filepath.Join(dir, "notes.txt"), "", "content/acme/notes.txt", nil)
	require.NoError(t, err)
	assert.Equal(t, devconsole.ArtifactContentFile, given.Type)
	assert.Equal(t, "/content/acme/notes.txt", given.ContentPath, "a relative path would put the content nowhere")

	_, err = Prepare(filepath.Join(dir, "notes.txt"), devconsole.ArtifactContentFile, "", nil)
	assert.ErrorContains(t, err, "needs its repository path")
	_, err = Prepare(filepath.Join(dir, "jcr_root/apps/acme/config/com.acme.Service.cfg.json"), "", "/apps/acme/config/x.json", nil)
	assert.ErrorContains(t, err, "only with content-file or content-xml")
	_, err = Prepare(filepath.Join(dir, "jcr_root"), "", "/content", nil)
	assert.ErrorContains(t, err, "only with a single file")
}
