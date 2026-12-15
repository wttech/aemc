package cm

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/samber/lo"
)

// LogOption is a log Cloud Manager keeps of an environment: a service, e.g. 'publish', and a log name, e.g. 'aemerror'.
type LogOption struct {
	Service string `json:"service" yaml:"service"`
	Name    string `json:"name" yaml:"name"`
}

func (o LogOption) String() string { return o.Service + " " + o.Name }

// LogFile is the log of one service and name on one day (UTC), as Cloud Manager lists it.
type LogFile struct {
	Service string `json:"service" yaml:"service"`
	Name    string `json:"name" yaml:"name"`
	Date    string `json:"date" yaml:"date"`
	Links   Links  `json:"_links" yaml:"-"`
}

func (f LogFile) Option() LogOption { return LogOption{Service: f.Service, Name: f.Name} }

func (f LogFile) String() string { return fmt.Sprintf("%s of %s", f.Option(), f.Date) }

type logFileList struct {
	Embedded struct {
		Downloads []LogFile `json:"downloads"`
	} `json:"_embedded"`
}

// Link relations of environment logs.
const (
	relEnvironmentLogs = "logs"
	relLogsDownload    = "logs/download"
	relLogsTail        = "logs/tail"
)

// LogDateLayout is how Cloud Manager writes the day of a log.
const LogDateLayout = time.DateOnly

// LogDays bounds how many days back Cloud Manager lists logs.
const (
	LogDaysMin = 1
	LogDaysMax = 7
)

// LogQuery selects logs to list: services and names (none: all of them) and how many days back.
type LogQuery struct {
	Services []string
	Names    []string
	Days     int
}

// LogFiles lists the logs of an environment, newest first for each service and name.
func (c *Client) LogFiles(ctx context.Context, environment Environment, query LogQuery) ([]LogFile, error) {
	href, err := c.Follow(environment.Links, relEnvironmentLogs, map[string]string{"days": fmt.Sprint(query.Days)})
	if err != nil {
		return nil, err
	}
	href, err = logQuery(href, query)
	if err != nil {
		return nil, err
	}
	var list logFileList
	if err := c.Get(ctx, href, &list); err != nil {
		return nil, err
	}
	return list.Embedded.Downloads, nil
}

// logQuery puts the services and names into the expanded link. Its template takes one value of each, while Cloud Manager
// selects several by repeated parameters and refuses a comma-separated or empty one (Adobe behavior cm-log-query-lists).
func logQuery(href string, query LogQuery) (string, error) {
	parsed, err := url.Parse(href)
	if err != nil {
		return "", fmt.Errorf("cannot parse the link to logs '%s': %w", href, err)
	}
	values := parsed.Query()
	for param, selected := range map[string][]string{"service": query.Services, "name": query.Names} {
		values.Del(param)
		for _, value := range selected {
			values.Add(param, value)
		}
	}
	parsed.RawQuery = values.Encode()
	return parsed.String(), nil
}

// LogDownloadURL is the signed, short-lived address of the compressed copy of a log.
func (c *Client) LogDownloadURL(ctx context.Context, file LogFile) (string, error) {
	href, err := c.Follow(file.Links, relLogsDownload, nil)
	if err != nil {
		return "", err
	}
	var log stepLog
	if err := c.Get(ctx, href, &log); err != nil {
		return "", err
	}
	if log.Redirect == "" {
		return "", fmt.Errorf("Cloud Manager API gave no address of the log %s", file)
	}
	return log.Redirect, nil
}

// LiveLogURL is the signed address of the plain log as it is being written; only the newest day of a log has one.
func (c *Client) LiveLogURL(file LogFile) (string, bool) {
	link, ok := file.Links[c.Rel(relLogsTail)]
	return link.Href, ok && link.Href != ""
}

// LogOptionsError tells that an environment keeps no such log, naming the ones it keeps.
type LogOptionsError struct {
	Environment string
	Wanted      string
	Available   []LogOption
}

func (e *LogOptionsError) Error() string {
	byService := map[string][]string{}
	for _, option := range e.Available {
		byService[option.Service] = append(byService[option.Service], option.Name)
	}
	services := lo.Keys(byService)
	sort.Strings(services)
	kept := lo.Map(services, func(service string, _ int) string {
		return fmt.Sprintf("%s (%s)", service, strings.Join(byService[service], ", "))
	})
	return fmt.Sprintf("environment '%s' keeps no log %s; it keeps logs of %s", e.Environment, e.Wanted, strings.Join(kept, "; "))
}

// CheckLogQuery refuses services and names an environment keeps no log of, so a typo is told before any request.
// An environment listing no options is not checked, as Cloud Manager judges the query then.
func CheckLogQuery(environment Environment, services, names []string) error {
	if len(environment.LogOptions) == 0 {
		return nil
	}
	for _, service := range services {
		if !lo.ContainsBy(environment.LogOptions, func(o LogOption) bool { return o.Service == service }) {
			return &LogOptionsError{Environment: environment.Name, Wanted: fmt.Sprintf("of service '%s'", service), Available: environment.LogOptions}
		}
	}
	for _, name := range names {
		matching := lo.Filter(environment.LogOptions, func(o LogOption, _ int) bool {
			return o.Name == name && (len(services) == 0 || slices.Contains(services, o.Service))
		})
		if len(matching) == 0 {
			return &LogOptionsError{Environment: environment.Name, Wanted: fmt.Sprintf("'%s'%s", name, servicesSuffix(services)), Available: environment.LogOptions}
		}
	}
	return nil
}

func servicesSuffix(services []string) string {
	if len(services) == 0 {
		return ""
	}
	return fmt.Sprintf(" of service '%s'", strings.Join(services, "', '"))
}

// LogsOf keeps the logs of one service and name, oldest first.
func LogsOf(files []LogFile, option LogOption) []LogFile {
	selected := lo.Filter(files, func(f LogFile, _ int) bool { return f.Option() == option })
	sort.SliceStable(selected, func(i, j int) bool { return selected[i].Date < selected[j].Date })
	return selected
}

// LogDay is the day (UTC) a log of that moment is written to.
func LogDay(moment time.Time) string { return moment.UTC().Format(LogDateLayout) }
