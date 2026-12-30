// Package jobs holds scheduled work.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"pipeline/internal/backup"
	"pipeline/internal/database"
)

// next is the first 03:40 in loc after now.
func next(now time.Time, loc *time.Location) time.Time {
	y, m, d := now.In(loc).Date()
	at := time.Date(y, m, d, 3, 40, 0, 0, loc)
	if !at.After(now) {
		at = time.Date(y, m, d+1, 3, 40, 0, 0, loc)
	}
	return at
}

// HeartbeatEnv names the optional URL to GET after a successful backup, such as
// an Uptime Kuma push monitor. It is a secret, so it is never logged.
const HeartbeatEnv = "BACKUP_HEARTBEAT_URL"

// Backups dumps the database to R2 every night until ctx ends. A missed night is
// not caught up. A failure is logged, and the heartbeat (if set) is not sent, so
// the monitor on the other end raises the alarm.
func Backups(ctx context.Context, loc *time.Location) {
	for {
		timer := time.NewTimer(time.Until(next(time.Now(), loc)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		finish(ctx, nightly(ctx), os.Getenv(HeartbeatEnv))
	}
}

// finish logs the outcome of a backup. Only a success pings heartbeatURL, so a
// missing ping is the signal that something is wrong.
func finish(ctx context.Context, err error, heartbeatURL string) {
	if err != nil {
		slog.Error("database backup failed", "error", err, "heartbeat", "not sent")
		return
	}
	slog.Info("database backed up")
	if heartbeatURL = strings.TrimSpace(heartbeatURL); heartbeatURL == "" {
		return
	}
	if err := ping(ctx, heartbeatURL); err != nil {
		slog.Warn("backup heartbeat failed", "error", err)
	}
}

// ping makes one GET. Errors never include the URL, which carries a secret.
func ping(ctx context.Context, target string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return errors.New("the URL is not valid")
	}
	if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
		return errors.New("the URL must start with http:// or https://")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return nil
}

func nightly(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, time.Hour)
	defer cancel()
	store, err := backup.R2FromEnv()
	if err != nil {
		return &backup.StepError{Step: "configuration", Err: err}
	}
	return backup.Run(ctx, store, backup.PgDump(database.ConfigFromEnv()), time.Now())
}
