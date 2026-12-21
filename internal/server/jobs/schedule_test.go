package jobs

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// With no bucket configured each run fails before it touches the database, so
// the log shows when the scheduler ran and that a failure does not stop it.
func TestBackupsRunsEveryNightUntilStopped(t *testing.T) {
	for _, n := range []string{"R2_ACCOUNT_ID", "R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY", "R2_BUCKET"} {
		t.Setenv(n, "")
	}
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	// The clock here is fake and starts at midnight UTC on 2000-01-01.
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			Backups(ctx, time.UTC)
			close(done)
		}()
		runs := func(after time.Duration, want int) {
			t.Helper()
			time.Sleep(after)
			synctest.Wait()
			if got := strings.Count(log.String(), `msg="database backup failed"`); got != want {
				t.Fatalf("at %v: %d runs, want %d\n%s", time.Now().UTC(), got, want, log.String())
			}
		}

		runs(3*time.Hour+39*time.Minute, 0) // 03:39
		runs(time.Minute, 1)                // 03:40
		runs(24*time.Hour-time.Minute, 1)   // 03:39 the next day
		runs(time.Minute, 2)

		cancel()
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Fatal("still running after its context ended")
		}
		runs(48*time.Hour, 2)
	})
	if !strings.Contains(log.String(), "backup configuration") {
		t.Errorf("the failure does not say which step:\n%s", log.String())
	}
}
