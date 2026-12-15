package devconsole

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/wttech/aemc/pkg/common/httpx"
)

// The Rapid Development Environment (RDE) part of the API, as Adobe's 'aio aem rde' plugin uses it.

// Artifact types an RDE installs.
const (
	ArtifactBundle           = "osgi-bundle"
	ArtifactConfig           = "osgi-config"
	ArtifactContentPackage   = "content-package"
	ArtifactContentFile      = "content-file" // a single file put at a repository path
	ArtifactContentXML       = "content-xml"  // a node in FileVault XML ('.content.xml') put at a repository path
	ArtifactDispatcherConfig = "dispatcher-config"
	ArtifactFrontend         = "frontend"
	ArtifactEnvConfig        = "env-config"
)

// ArtifactTypes are the artifact types AEM Compose installs.
func ArtifactTypes() []string {
	return []string{ArtifactBundle, ArtifactConfig, ArtifactContentPackage, ArtifactContentFile, ArtifactContentXML, ArtifactDispatcherConfig, ArtifactFrontend, ArtifactEnvConfig}
}

// Update statuses; an update is pending until it is completed, failed or staged.
const (
	UpdateWaiting    = "waiting"
	UpdateProcessing = "processing"
	UpdateStaged     = "staged" // installed, applied after a restart
	UpdateCompleted  = "completed"
	UpdateFailed     = "failed"
)

// StatusReady is the status of an RDE that accepts updates.
const StatusReady = "Ready"

// ID is an identifier the API gives as a number or a string.
type ID string

func (i *ID) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		*i = ID(text)
		return nil
	}
	var number json.Number
	if err := json.Unmarshal(data, &number); err != nil {
		return fmt.Errorf("identifier is neither a string nor a number: %s", data)
	}
	*i = ID(number.String())
	return nil
}

// Services are the services an update applies to, given as one name or a list.
type Services []string

func (s *Services) UnmarshalJSON(data []byte) error {
	var one string
	if err := json.Unmarshal(data, &one); err == nil {
		*s = servicesOf(one)
		return nil
	}
	var many []string
	if err := json.Unmarshal(data, &many); err != nil {
		return fmt.Errorf("services are neither a name nor a list: %s", data)
	}
	*s = many
	return nil
}

func servicesOf(name string) Services {
	if name == "" {
		return nil
	}
	return Services{name}
}

// ArtifactMetadata describes an installed artifact; which fields are set depends on its type.
type ArtifactMetadata struct {
	Name               string `json:"name,omitempty" yaml:"name,omitempty"`
	BundleSymbolicName string `json:"bundleSymbolicName,omitempty" yaml:"bundle_symbolic_name,omitempty"`
	BundleName         string `json:"bundleName,omitempty" yaml:"bundle_name,omitempty"`
	BundleVersion      string `json:"bundleVersion,omitempty" yaml:"bundle_version,omitempty"`
	ConfigPID          string `json:"configPid,omitempty" yaml:"config_pid,omitempty"`
}

// Artifact is an OSGi bundle or configuration installed on one service of an RDE.
type Artifact struct {
	ID       ID               `json:"id" yaml:"id"`
	UpdateID ID               `json:"updateId,omitempty" yaml:"update_id,omitempty"`
	Service  string           `json:"service" yaml:"service"`
	Type     string           `json:"type" yaml:"type"`
	Metadata ArtifactMetadata `json:"metadata" yaml:"metadata"`
}

// Label names an artifact as people know it: a bundle by its symbolic name and version, a configuration by its PID.
func (a Artifact) Label() string {
	switch {
	case a.Metadata.BundleSymbolicName != "":
		return strings.TrimSuffix(a.Metadata.BundleSymbolicName+"-"+a.Metadata.BundleVersion, "-")
	case a.Metadata.ConfigPID != "":
		return a.Metadata.ConfigPID
	case a.Metadata.Name != "":
		return a.Metadata.Name
	default:
		return string(a.ID)
	}
}

// Matches tells whether ref names the artifact: a bundle symbolic name, optionally followed by '-<version>', or a configuration PID.
func (a Artifact) Matches(ref string) bool {
	switch a.Type {
	case ArtifactBundle:
		return a.Metadata.BundleSymbolicName == ref || a.Metadata.BundleSymbolicName+"-"+a.Metadata.BundleVersion == ref
	case ArtifactConfig:
		return a.Metadata.ConfigPID == ref
	default:
		return false
	}
}

// Artifacts are what an RDE has installed, with its status.
type Artifacts struct {
	Status string     `json:"status" yaml:"status"`
	Items  []Artifact `json:"items" yaml:"items"`
}

type artifactsPage struct {
	Status string     `json:"status"`
	Cursor string     `json:"cursor"`
	Items  []Artifact `json:"items"`
}

// Update is one change of an RDE: an installation or a deletion.
type Update struct {
	ID              ID                `json:"updateId" yaml:"id"`
	Action          string            `json:"action" yaml:"action"`
	Status          string            `json:"status" yaml:"status"`
	Type            string            `json:"type,omitempty" yaml:"type,omitempty"`
	Metadata        ArtifactMetadata  `json:"metadata" yaml:"metadata"`
	Services        Services          `json:"services,omitempty" yaml:"services,omitempty"`
	User            string            `json:"user,omitempty" yaml:"user,omitempty"`
	Timestamps      map[string]string `json:"timestamps,omitempty" yaml:"timestamps,omitempty"`
	DeletedArtifact *Artifact         `json:"deletedArtifact,omitempty" yaml:"deleted_artifact,omitempty"`
	Logs            []string          `json:"logs,omitempty" yaml:"logs,omitempty"`
}

// Pending tells whether the update is still being applied.
func (u Update) Pending() bool {
	return u.Status == UpdateWaiting || u.Status == UpdateProcessing
}

// Label names what the update changes, e.g. 'install osgi-config com.acme.Service on author'.
func (u Update) Label() string {
	label := u.Action
	switch {
	case u.DeletedArtifact != nil:
		label += " " + u.DeletedArtifact.Type + " " + u.DeletedArtifact.Label()
	case u.Metadata.Name != "":
		label += " " + u.Type + " " + u.Metadata.Name
	}
	switch {
	case u.Type == ArtifactDispatcherConfig:
		label += " on dispatcher"
	case len(u.Services) > 0:
		label += " on " + strings.Join(u.Services, ", ")
	}
	return label
}

type updateList struct {
	Status string   `json:"status"`
	Items  []Update `json:"items"`
}

// UpdateRequest announces an artifact to install; its file is uploaded to the address the API answers with.
type UpdateRequest struct {
	Service     string         `json:"service,omitempty"` // author or publish; empty for both
	FileSize    int64          `json:"fileSize"`
	Type        string         `json:"type"`
	Metadata    UpdateMetadata `json:"metadata"`
	ContentPath string         `json:"contentPath,omitempty"`
	Force       bool           `json:"force,omitempty"`
}

// UpdateMetadata names the uploaded file.
type UpdateMetadata struct {
	Name string `json:"name"`
}

// UpdateStep is an answer while an update is applied: the update, when the API gave it, and how long to wait before asking again.
type UpdateStep struct {
	Update     *Update
	RetryAfter time.Duration // zero when the update no longer changes
}

// Artifacts reads everything installed, following the pages of the listing.
func (c *Client) Artifacts(ctx context.Context) (*Artifacts, error) {
	result := &Artifacts{Items: []Artifact{}}
	cursor := ""
	for {
		path := "/rde-updates/artifacts"
		if cursor != "" {
			path += "?cursor=" + url.QueryEscape(cursor)
		}
		var page artifactsPage
		if err := c.call(ctx, http.MethodGet, path, &page); err != nil {
			return nil, err
		}
		result.Status = page.Status
		result.Items = append(result.Items, page.Items...)
		if page.Cursor == "" || page.Cursor == cursor {
			return result, nil
		}
		cursor = page.Cursor
	}
}

// Updates lists the updates applied so far, with the status of the RDE.
func (c *Client) Updates(ctx context.Context) (string, []Update, error) {
	var list updateList
	if err := c.call(ctx, http.MethodGet, "/rde-updates", &list); err != nil {
		return "", nil, err
	}
	return list.Status, list.Items, nil
}

// Update reads one update, without its log.
func (c *Client) Update(ctx context.Context, id ID) (*UpdateStep, error) {
	reply, err := c.exchange(ctx, http.MethodGet, "/rde-updates/"+url.PathEscape(string(id)), nil)
	if err != nil {
		return nil, err
	}
	return reply.updateStep()
}

// UpdateLog reads the log lines of an update; a log that is not there yet is an *APIError with status 404.
func (c *Client) UpdateLog(ctx context.Context, id ID) ([]string, error) {
	reply, err := c.exchange(ctx, http.MethodGet, "/rde-updates/"+url.PathEscape(string(id))+"/logs", nil)
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(string(reply.body))
	if strings.HasPrefix(text, "[") && strings.HasSuffix(text, "]") { // an older form of the log
		var lines []string
		if json.Unmarshal(reply.body, &lines) == nil {
			return lines, nil
		}
	}
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimRight(line, "\r"); strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	return lines, nil
}

// CreateUpdate announces an installation; it returns the update ID and the address to upload the file to.
// An RDE busy with another update answers with an *APIError (see Busy).
func (c *Client) CreateUpdate(ctx context.Context, request UpdateRequest) (ID, string, error) {
	reply, err := c.exchange(ctx, http.MethodPost, "/rde-updates", request)
	if err != nil {
		return "", "", err
	}
	var created struct {
		ID ID `json:"updateId"`
	}
	if err := reply.decode(&created); err != nil {
		return "", "", err
	}
	location := reply.header.Get("Location")
	if created.ID == "" || location == "" {
		return "", "", fmt.Errorf("AEM Developer Console API answered '%s' without an update ID or upload address; Adobe may have changed it", reply.path)
	}
	return created.ID, location, nil
}

// ApplyUpdate starts applying an update whose file is uploaded.
func (c *Client) ApplyUpdate(ctx context.Context, id ID) (*UpdateStep, error) {
	reply, err := c.exchange(ctx, http.MethodPut, "/rde-updates/"+url.PathEscape(string(id)), nil)
	if err != nil {
		return nil, err
	}
	return reply.updateStep()
}

// DeleteArtifact starts deleting an installed artifact; force deletes it while another update waits for its upload.
func (c *Client) DeleteArtifact(ctx context.Context, id ID, force bool) (*UpdateStep, error) {
	path := "/rde-updates/artifacts/" + url.PathEscape(string(id))
	if force {
		path += "?force=true"
	}
	reply, err := c.exchange(ctx, http.MethodDelete, path, nil)
	if err != nil {
		return nil, err
	}
	return reply.updateStep()
}

func (r reply) updateStep() (*UpdateStep, error) {
	step := &UpdateStep{}
	if wait, ok := httpx.RetryAfter(r.header.Get("Retry-After")); ok {
		// an update is still applied while answered with Retry-After, even 'Retry-After: 0' (Adobe behavior rde-update-retry-after)
		step.RetryAfter = max(wait, time.Millisecond)
	}
	if len(bytes.TrimSpace(r.body)) > 0 {
		update := new(Update)
		if err := r.decode(update); err != nil {
			return nil, err
		}
		step.Update = update
	}
	return step, nil
}

// Busy tells whether err is the API refusing a change as the RDE applies another one.
func Busy(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	body := strings.TrimSpace(apiErr.Body)
	return body == "Deployment in progress" || body == "Concurrent modification"
}

// Restart restarts the author and publish services.
func (c *Client) Restart(ctx context.Context) error {
	_, err := c.exchange(ctx, http.MethodPost, "/rde-runtime/restart", struct{}{})
	return err
}

// Reset resets the RDE through its own API: keepMutableContent keeps the content, force builds the base repository anew.
func (c *Client) Reset(ctx context.Context, keepMutableContent, force bool) error {
	_, err := c.exchange(ctx, http.MethodPost, "/rde-runtime/reset", map[string]bool{"keep-mutable-content": keepMutableContent, "force": force})
	return err
}

// LogLevels of a logger in a log configuration.
var LogLevels = []string{"TRACE", "DEBUG", "INFO", "WARN", "ERROR"}

// Logger is a logger, by package or class name, and the level it logs from.
type Logger struct {
	Name  string `json:"logger" yaml:"logger"`
	Level string `json:"level" yaml:"level"`
}

// LogConfig is a log configuration of a service, whose lines are read with LogTail.
type LogConfig struct {
	ID      ID       `json:"id" yaml:"id"`
	Format  string   `json:"format,omitempty" yaml:"format,omitempty"`
	Loggers []Logger `json:"names,omitempty" yaml:"loggers,omitempty"`
}

type logConfigList struct {
	Items []LogConfig `json:"items"`
}

// CreateLog adds a log configuration to a service; the service holds only a few, so a full one answers with status 405.
func (c *Client) CreateLog(ctx context.Context, service string, format string, loggers []Logger) (*LogConfig, error) {
	body := map[string]any{"names": loggers}
	if format != "" {
		body["format"] = format
	}
	reply, err := c.exchange(ctx, http.MethodPost, "/runtime/"+url.PathEscape(service)+"/logs", body)
	if err != nil {
		return nil, err
	}
	config := new(LogConfig)
	return config, reply.decode(config)
}

// Logs lists the log configurations of a service.
func (c *Client) Logs(ctx context.Context, service string) ([]LogConfig, error) {
	var list logConfigList
	if err := c.call(ctx, http.MethodGet, "/runtime/"+url.PathEscape(service)+"/logs", &list); err != nil {
		return nil, err
	}
	return list.Items, nil
}

// LogTail reads the lines logged since the previous call; a removed configuration answers with status 404.
func (c *Client) LogTail(ctx context.Context, service string, id ID) (string, error) {
	reply, err := c.exchange(ctx, http.MethodGet, "/runtime/"+url.PathEscape(service)+"/logs/"+url.PathEscape(string(id))+"/tail", nil)
	if err != nil {
		return "", err
	}
	return string(reply.body), nil
}

// DeleteLog removes a log configuration; one already gone is no error.
func (c *Client) DeleteLog(ctx context.Context, service string, id ID) error {
	_, err := c.exchange(ctx, http.MethodDelete, "/runtime/"+url.PathEscape(service)+"/logs/"+url.PathEscape(string(id)), nil)
	if HasStatus(err, http.StatusNotFound) {
		return nil
	}
	return err
}
