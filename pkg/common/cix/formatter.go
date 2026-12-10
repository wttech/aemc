package cix

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"maps"
	"strings"
	"time"

	log "github.com/sirupsen/logrus"
)

// ExcerptField is the log entry field carrying an Excerpt, written after the entry as a collapsible section.
const ExcerptField = "excerpt"

// Excerpt is a block of lines from elsewhere (e.g. the end of a build log) shown under a title.
type Excerpt struct {
	Title string
	Lines []string
}

// Formatter decorates a logrus formatter with a CI service's markers: an error entry is also written as an error
// annotation, and an entry's Excerpt as a collapsible section.
type Formatter struct {
	inner   log.Formatter
	markers markers
}

func NewFormatter(inner log.Formatter, platform Platform) *Formatter {
	return newFormatter(inner, platform, time.Now, randomToken)
}

func newFormatter(inner log.Formatter, platform Platform, now func() time.Time, token func() string) *Formatter {
	return &Formatter{inner: inner, markers: newMarkers(platform, now, token)}
}

func (f *Formatter) Format(entry *log.Entry) ([]byte, error) {
	excerpt, hasExcerpt := entry.Data[ExcerptField].(Excerpt)
	if hasExcerpt {
		entry = withoutField(entry, ExcerptField)
	}
	formatted, err := f.inner.Format(entry)
	if err != nil {
		return nil, err
	}
	out := bytes.NewBuffer(formatted)
	if entry.Level <= log.ErrorLevel {
		if annotation := f.markers.errorAnnotation(stripColors(entry.Message)); annotation != "" {
			writeLines(out, annotation)
		}
	}
	if hasExcerpt {
		writeLines(out, f.markers.section(excerpt.Title, excerpt.Lines)...)
	}
	return out.Bytes(), nil
}

// withoutField is a copy of the entry without one field, leaving the original to other formatters and hooks.
func withoutField(entry *log.Entry, key string) *log.Entry {
	clone := *entry
	clone.Data = maps.Clone(entry.Data)
	delete(clone.Data, key)
	return &clone
}

func writeLines(out *bytes.Buffer, lines ...string) {
	for _, line := range lines {
		out.WriteString(strings.TrimSuffix(line, "\n"))
		out.WriteByte('\n')
	}
}

// randomToken is unguessable, so that lines of a section cannot resume the command processing GitHub stops for them.
func randomToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
