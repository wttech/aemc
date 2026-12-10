package pkg

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/common/cix"
	"github.com/wttech/aemc/pkg/common/logx"
)

// errorLogEntryStart matches the first line of an entry in the AEM error log, e.g. '10.12.2026 10:30:12.345 *ERROR* [thread] ...'.
var errorLogEntryStart = regexp.MustCompile(`^\d{2}\.\d{2}\.\d{4} \d{2}:\d{2}:\d{2}\.\d{3} \*[A-Z]+\*`)

// installLog captures what a local instance writes to its error log while a package installs, to show it when the
// install fails. Nothing is read unless it fails.
type installLog struct {
	pm   *PackageManager
	mark logx.Mark
}

// markInstallLog remembers how far the error log is written; nil when there is none to read: the instance is not
// local, the feature is off (or keeps no lines), or the log is not on this machine (e.g. AEM runs in a container).
func (pm *PackageManager) markInstallLog() *installLog {
	if !pm.InstallLogEnabled || pm.InstallLogTailLines <= 0 || !pm.instance.IsLocal() {
		return nil
	}
	file := pm.instance.Local().ErrorLogFile()
	mark, err := logx.MarkFile(file)
	if err != nil {
		log.Warnf("%s > cannot read error log '%s': %s", pm.instance.IDColor(), file, err)
		return nil
	}
	if !mark.Exists() {
		log.Debugf("%s > skipping error log '%s' as it does not exist", pm.instance.IDColor(), file)
		return nil
	}
	return &installLog{pm: pm, mark: mark}
}

// report logs the error log lines written since the mark as an excerpt; a log that cannot be read is only a warning,
// as the install failure is reported anyway.
func (l *installLog) report(remotePath string) {
	if l == nil {
		return
	}
	instance := l.pm.instance
	tail := logx.NewTail(l.pm.InstallLogTailLines, errorLogEntryStart.MatchString)
	complete, err := logx.ReadSince(l.mark, tail.Add)
	if err != nil {
		log.Warnf("%s > cannot read error log '%s': %s", instance.IDColor(), l.mark.File, err)
		return
	}
	lines := tail.Lines()
	name := filepath.Base(remotePath)
	if len(lines) == 0 {
		log.Infof("%s > error log has no entries from installing package '%s'", instance.IDColor(), name)
		return
	}
	excerpt := cix.Excerpt{Title: installLogTitle(instance.ID(), name, tail.Cut(), complete), Lines: lines}
	log.WithField(cix.ExcerptField, excerpt).Warnf("%s > error log has entries from installing package '%s'", instance.IDColor(), name)
}

func installLogTitle(instanceID, packageName string, cut int, complete bool) string {
	var notes []string
	if cut > 0 {
		notes = append(notes, fmt.Sprintf("%d earlier lines cut", cut))
	}
	if !complete {
		notes = append(notes, "lines from a rotated log missing")
	}
	title := fmt.Sprintf("%s > error log while installing package '%s'", instanceID, packageName)
	if len(notes) > 0 {
		title += " (" + strings.Join(notes, ", ") + ")"
	}
	return title
}
