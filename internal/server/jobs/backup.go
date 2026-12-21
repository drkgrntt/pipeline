// Package jobs holds scheduled work.
package jobs

import (
	"context"
	"log/slog"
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

// Backups dumps the database to R2 every night until ctx ends. A missed night is
// not caught up, and failures are only logged.
func Backups(ctx context.Context, loc *time.Location) {
	for {
		timer := time.NewTimer(time.Until(next(time.Now(), loc)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if err := nightly(ctx); err != nil {
			slog.Error("database backup failed", "error", err)
		} else {
			slog.Info("database backed up")
		}
	}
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
