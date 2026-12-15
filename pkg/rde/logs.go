package rde

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/devconsole"
)

// LogOptions say what to follow in the log of a service.
type LogOptions struct {
	Service  string
	Loggers  []devconsole.Logger // none follows the root logger at INFO
	Format   string              // logback pattern; empty for the RDE's default
	Replace  bool                // remove the oldest log configuration when the service holds as many as it can
	Duration time.Duration       // how long to follow; zero until interrupted
}

// ParseLogger reads '<level>=<logger>', e.g. 'debug=com.acme'; an empty logger is the root logger.
func ParseLogger(value string) (devconsole.Logger, error) {
	level, name, ok := strings.Cut(value, "=")
	level = strings.ToUpper(strings.TrimSpace(level))
	if !ok || !lo.Contains(devconsole.LogLevels, level) {
		return devconsole.Logger{}, fmt.Errorf("logger '%s' must be '<level>=<package or class>', with a level of %s", value, strings.ToLower(strings.Join(devconsole.LogLevels, ", ")))
	}
	return devconsole.Logger{Name: strings.TrimSpace(name), Level: level}, nil
}

// FollowLog adds a log configuration to a service and passes its new lines to line until ctx is done or the duration passes;
// the configuration is removed at the end, as a service holds only a few.
func (r RDE) FollowLog(ctx context.Context, opts LogOptions, line func(string)) error {
	loggers := opts.Loggers
	if len(loggers) == 0 {
		loggers = []devconsole.Logger{{Name: "", Level: "INFO"}}
	}
	config, err := r.createLog(ctx, opts, loggers)
	if err != nil {
		return err
	}
	log.Infof("RDE %s > %s > following log %s; stop with Ctrl+C", r.Name, opts.Service, loggersLabel(loggers))
	defer r.removeLog(opts.Service, config.ID)
	if opts.Duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Duration)
		defer cancel()
	}
	for {
		tail, err := r.Client.LogTail(ctx, opts.Service, config.ID)
		switch {
		case err == nil:
			for _, text := range strings.Split(strings.TrimRight(tail, "\r\n"), "\n") {
				if text = strings.TrimRight(text, "\r"); text != "" {
					line(text)
				}
			}
		case ctx.Err() != nil:
			return nil
		case devconsole.HasStatus(err, http.StatusNotFound):
			return fmt.Errorf("RDE %s > %s > the log configuration was removed, e.g. replaced by another one", r.Name, opts.Service)
		case transient(err):
			log.Warnf("RDE %s > %s > cannot read the log, trying again: %s", r.Name, opts.Service, err)
		default:
			return r.wrap(err)
		}
		if pause(ctx, r.Settings.LogInterval) != nil {
			return nil
		}
	}
}

func (r RDE) createLog(ctx context.Context, opts LogOptions, loggers []devconsole.Logger) (*devconsole.LogConfig, error) {
	config, err := r.Client.CreateLog(ctx, opts.Service, opts.Format, loggers)
	if !devconsole.HasStatus(err, http.StatusMethodNotAllowed) {
		if err != nil {
			return nil, r.wrap(err)
		}
		return config, nil
	}
	// a service holds only a few log configurations and refuses another one with 405 (Adobe behavior rde-log-limit)
	existing, listErr := r.Client.Logs(ctx, opts.Service)
	if listErr != nil {
		return nil, r.wrap(listErr)
	}
	labels := lo.Map(existing, func(c devconsole.LogConfig, _ int) string { return loggersLabel(c.Loggers) })
	if !opts.Replace || len(existing) == 0 {
		return nil, fmt.Errorf("RDE %s > %s holds as many log configurations as it can (%s); remove the oldest with '--replace'", r.Name, opts.Service, strings.Join(labels, "; "))
	}
	log.Infof("RDE %s > %s > removing the oldest log configuration %s", r.Name, opts.Service, labels[0])
	if err := r.Client.DeleteLog(ctx, opts.Service, existing[0].ID); err != nil {
		return nil, r.wrap(err)
	}
	if config, err = r.Client.CreateLog(ctx, opts.Service, opts.Format, loggers); err != nil {
		return nil, r.wrap(err)
	}
	return config, nil
}

// removeLog removes a log configuration also after ctx is done, e.g. on Ctrl+C.
func (r RDE) removeLog(service string, id devconsole.ID) {
	ctx, cancel := context.WithTimeout(context.Background(), r.Settings.RequestTimeout)
	defer cancel()
	if err := r.Client.DeleteLog(ctx, service, id); err != nil {
		log.Warnf("RDE %s > %s > cannot remove the log configuration '%s': %s", r.Name, service, id, err)
		return
	}
	log.Infof("RDE %s > %s > log configuration removed", r.Name, service)
}

func loggersLabel(loggers []devconsole.Logger) string {
	return strings.Join(lo.Map(loggers, func(l devconsole.Logger, _ int) string {
		return strings.ToLower(l.Level) + "=" + lo.CoalesceOrEmpty(l.Name, "<root>")
	}), " ")
}
