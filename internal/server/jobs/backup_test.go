package jobs

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestHeartbeat(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/push/secret-token" {
			hits.Add(1)
		}
	}))
	t.Cleanup(srv.Close)
	url := srv.URL + "/api/push/secret-token"

	for name, c := range map[string]struct {
		err  error
		url  string
		want int32
	}{
		"success pings":         {nil, url, 1},
		"failure pings nothing": {errors.New("boom"), url, 0},
		"unset does nothing":    {nil, "", 0},
		"blank does nothing":    {nil, "  ", 0},
	} {
		hits.Store(0)
		finish(context.Background(), c.err, c.url)
		if got := hits.Load(); got != c.want {
			t.Errorf("%s: %d pings, want %d", name, got, c.want)
		}
	}
}

func TestHeartbeatProblemsAreLoggedWithoutTheURL(t *testing.T) {
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	down := httptest.NewServer(http.NotFoundHandler())
	down.Close() // nothing listens here now
	finish(context.Background(), nil, down.URL+"/secret-token")
	finish(context.Background(), nil, "ftp://example.com/secret-token")
	if !strings.Contains(log.String(), "backup heartbeat failed") {
		t.Errorf("failure not logged:\n%s", log.String())
	}
	if strings.Contains(log.String(), "secret-token") {
		t.Errorf("the URL leaked into the log:\n%s", log.String())
	}

	log.Reset()
	finish(context.Background(), errors.New("boom"), "http://example.invalid/x")
	if !strings.Contains(log.String(), "level=ERROR") || !strings.Contains(log.String(), "heartbeat=\"not sent\"") {
		t.Errorf("failed backup not loud:\n%s", log.String())
	}
}

func TestNextRun(t *testing.T) {
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Fatal(err)
	}
	at := func(month time.Month, day, hour, min int) time.Time {
		return time.Date(2026, month, day, hour, min, 0, 0, loc)
	}
	for name, c := range map[string]struct{ now, want time.Time }{
		"before":            {at(5, 1, 1, 0), at(5, 1, 3, 40)},
		"exactly":           {at(5, 1, 3, 40), at(5, 2, 3, 40)},
		"after":             {at(5, 1, 12, 0), at(5, 2, 3, 40)},
		"month end":         {at(5, 31, 12, 0), at(6, 1, 3, 40)},
		"clocks go forward": {at(3, 7, 12, 0), at(3, 8, 3, 40)},
		// The same instant given in UTC.
		"utc input": {at(5, 1, 1, 0).UTC(), at(5, 1, 3, 40)},
	} {
		if got := next(c.now, loc); !got.Equal(c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
