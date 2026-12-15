package cm

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/common/fmtx"
)

// EnvironmentLogs reads the logs of an environment, which needs its 'availableLogOptions' (read through its 'self' link).
type EnvironmentLogs struct {
	Client      *Client
	Reader      LogReader
	Environment Environment
	// Ready are the statuses of a running environment, which writes logs.
	Ready []string
}

// List lists the logs selected by query; services and names the environment keeps no log of are refused before any request.
func (l EnvironmentLogs) List(ctx context.Context, query LogQuery) ([]LogFile, error) {
	if err := CheckLogQuery(l.Environment, query.Services, query.Names); err != nil {
		return nil, err
	}
	return l.Client.LogFiles(ctx, l.Environment, query)
}

// DownloadOptions say which days of a log are downloaded: one date, the last days (oldest first), else the newest day.
type DownloadOptions struct {
	Date string
	Days int
}

// Download writes the days of a log one after another and returns them.
func (l EnvironmentLogs) Download(ctx context.Context, option LogOption, opts DownloadOptions, w io.Writer) ([]LogFile, error) {
	days := lo.Ternary(opts.Days > 0, opts.Days, LogDaysMin)
	if opts.Date != "" {
		days = LogDaysMax
	}
	listed, err := l.List(ctx, LogQuery{Services: []string{option.Service}, Names: []string{option.Name}, Days: days})
	if err != nil {
		return nil, err
	}
	files := LogsOf(listed, option)
	if len(files) == 0 {
		return nil, fmt.Errorf("environment %s has no log %s of the last %d day(s)%s", fmtx.Quote(l.Environment.Name), option, days, l.quietHint())
	}
	switch {
	case opts.Date != "":
		// a download link of a day without a log leads to an unsigned address, so only listed days are downloaded (Adobe behavior cm-log-download-unlisted)
		file, ok := lo.Find(files, func(f LogFile) bool { return f.Date == opts.Date })
		if !ok {
			return nil, fmt.Errorf("environment %s has no log %s of %s; it has one of %s", fmtx.Quote(l.Environment.Name), option, opts.Date,
				strings.Join(lo.Map(files, func(f LogFile, _ int) string { return f.Date }), ", "))
		}
		files = []LogFile{file}
	case opts.Days == 0:
		files = files[len(files)-1:]
		l.warnPastDay(files[0])
	}
	for _, file := range files {
		if err := l.download(ctx, file, w); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// download writes one day of a log. The compressed copy lags the log being written by about half an hour, so the newest
// day, which has a live file, is read from that instead (Adobe behavior cm-log-gzip-lag).
func (l EnvironmentLogs) download(ctx context.Context, file LogFile, w io.Writer) error {
	if address, ok := l.Client.LiveLogURL(file); ok {
		return l.Reader.Download(ctx, address, w)
	}
	address, err := l.Client.LogDownloadURL(ctx, file)
	if err != nil {
		return err
	}
	return l.Reader.DownloadCompressed(ctx, address, w)
}

// Tail writes the last lines of the newest day of a log, then what is added to it, also on the next days, until ctx ends.
func (l EnvironmentLogs) Tail(ctx context.Context, option LogOption, lines int, w io.Writer) error {
	if err := CheckLogQuery(l.Environment, []string{option.Service}, []string{option.Name}); err != nil {
		return err
	}
	live := func(ctx context.Context) (LiveLog, error) { return l.live(ctx, option) }
	current, err := live(ctx)
	if err != nil {
		return err
	}
	l.warnPastDay(LogFile{Service: option.Service, Name: option.Name, Date: current.Date})
	offset, err := l.Reader.TailLive(ctx, current.Address, lines, w)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	return l.Reader.FollowLive(ctx, live, current, offset, w)
}

// live is the file the newest day of a log is written to.
func (l EnvironmentLogs) live(ctx context.Context, option LogOption) (LiveLog, error) {
	listed, err := l.Client.LogFiles(ctx, l.Environment, LogQuery{Services: []string{option.Service}, Names: []string{option.Name}, Days: LogDaysMin})
	if err != nil {
		return LiveLog{}, err
	}
	files := LogsOf(listed, option)
	if len(files) == 0 {
		return LiveLog{}, fmt.Errorf("environment %s has no log %s of today or yesterday%s", fmtx.Quote(l.Environment.Name), option, l.quietHint())
	}
	newest := files[len(files)-1]
	address, ok := l.Client.LiveLogURL(newest)
	if !ok {
		return LiveLog{}, fmt.Errorf("Cloud Manager API gave no address to follow the log %s; Adobe may have changed the API", newest)
	}
	return LiveLog{Date: newest.Date, Address: address}, nil
}

// warnPastDay tells that the newest log is not of today: a day without anything logged has no log at all, e.g. while the
// environment is hibernated (Adobe behavior cm-log-day-without-file).
func (l EnvironmentLogs) warnPastDay(newest LogFile) {
	if today := LogDay(l.Reader.now()); newest.Date < today {
		log.Warnf("environment %s > the newest log %s is of %s, nothing was logged on %s (UTC) yet%s", fmtx.Quote(l.Environment.Name), newest.Option(), newest.Date, today, l.quietHint())
	}
}

// quietHint names the status of an environment that writes no logs as it does not run.
func (l EnvironmentLogs) quietHint() string {
	if l.Environment.Status == "" || lo.Contains(l.Ready, l.Environment.Status) {
		return ""
	}
	return fmt.Sprintf("; the environment is %s", l.Environment.Status)
}
