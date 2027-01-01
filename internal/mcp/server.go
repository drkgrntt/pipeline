// Package mcp exposes the domain packages as MCP tools. Tools parse input, call
// the domain and shape the result: no SQL and no rules of their own. There are
// deliberately no tools that delete.
package mcp

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/drkgrntt/appkit/usage"
	"github.com/google/uuid"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"pipeline/internal/apperr"
	"pipeline/internal/dates"
)

// callTimeout bounds one tool call.
const callTimeout = 30 * time.Second

// pageSize caps each list. There are no pages: narrow the query instead.
const pageSize = 50

// Config is what the tools need.
type Config struct {
	DB       *sql.DB
	Location *time.Location
	Now      func() time.Time
}

type tools struct{ Config }

type writeKey struct{}

// WithWrite marks a request as coming from a token that may write.
func WithWrite(ctx context.Context, canWrite bool) context.Context {
	return context.WithValue(ctx, writeKey{}, canWrite)
}

// NewHandler serves MCP over streamable HTTP. It does no authentication: the
// caller must do that and mark writers with WithWrite. Unmarked requests are
// read-only. A read-only server has no write tools at all.
func NewHandler(cfg Config) http.Handler {
	t := tools{cfg}
	reader, writer := t.newServer(false), t.newServer(true)
	return sdk.NewStreamableHTTPHandler(func(r *http.Request) *sdk.Server {
		if ok, _ := r.Context().Value(writeKey{}).(bool); ok {
			return writer
		}
		return reader
	}, &sdk.StreamableHTTPOptions{
		// Plain request and response: fasthttp cannot stream through the bridge.
		Stateless:    true,
		JSONResponse: true,
		// Every request carries a bearer token and the Origin is checked, so the
		// loopback Host check would only break the proxy in front.
		DisableLocalhostProtection:   true,
		MaxRequestBodyBytes:          1 << 20,
		PropagateRequestCancellation: true,
	})
}

func (t tools) newServer(canWrite bool) *sdk.Server {
	s := sdk.NewServer(&sdk.Implementation{Name: "pipeline", Version: "1"}, &sdk.ServerOptions{
		Instructions: "A CRM for one freelancer: companies, contacts, leads, follow-up reminders and notes. " +
			"Money is a decimal string in dollars such as \"2500.00\". Dates are YYYY-MM-DD. " +
			"Search before creating, to avoid duplicates. Nothing here can delete records.",
	})
	// Tools run on the SDK's goroutines, out of reach of Fiber's recover.
	s.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (res sdk.Result, err error) {
			defer func() {
				if p := recover(); p != nil {
					slog.Error("mcp panic", "method", method, "panic", p, "stack", string(debug.Stack()))
					err = errors.New("something went wrong")
				}
			}()
			return next(ctx, method, req)
		}
	})
	t.addReadTools(s)
	if canWrite {
		t.addWriteTools(s)
	}
	return s
}

// add registers a tool, keeping internal error text away from the client.
func add[In any](s *sdk.Server, name, description string, readOnly bool, fn func(context.Context, In) (any, error)) {
	destructive := false
	sdk.AddTool(s, &sdk.Tool{
		Name:        name,
		Description: description,
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: readOnly, DestructiveHint: &destructive},
	}, func(ctx context.Context, _ *sdk.CallToolRequest, in In) (*sdk.CallToolResult, any, error) {
		ctx, cancel := context.WithTimeout(ctx, callTimeout)
		defer cancel()
		out, err := fn(ctx, in)
		if err == nil {
			usage.CountTool(ctx, name)
			return nil, out, nil
		}
		if msg, ok := apperr.Message(err); ok {
			return nil, nil, errors.New(msg)
		}
		if errors.Is(err, apperr.ErrNotFound) {
			return nil, nil, errors.New("not found")
		}
		slog.Error("mcp tool failed", "tool", name, "error", err)
		return nil, nil, errors.New("something went wrong")
	})
}

// day parses an optional date; blank gives fallback.
func day(label, s string, fallback dates.Date) (dates.Date, error) {
	if s = strings.TrimSpace(s); s == "" {
		return fallback, nil
	}
	d, err := dates.Parse(s)
	if err != nil {
		return d, apperr.Invalid(label + " must be a date such as 2026-03-31.")
	}
	return d, nil
}

// id parses an optional id; blank gives none.
func id(label, s string) (uuid.NullUUID, error) {
	if s = strings.TrimSpace(s); s == "" {
		return uuid.NullUUID{}, nil
	}
	v, err := uuid.Parse(s)
	if err != nil {
		return uuid.NullUUID{}, apperr.Invalid(label + " is not a valid id.")
	}
	return uuid.NullUUID{UUID: v, Valid: true}, nil
}

// requiredID is id, but blank is an error.
func requiredID(label, s string) (uuid.UUID, error) {
	v, err := id(label, s)
	if err == nil && !v.Valid {
		err = apperr.Invalid(label + " is required.")
	}
	return v.UUID, err
}

// limit cuts a list to what one call should return.
func limit[T any](all []T, more bool) list {
	if len(all) > pageSize {
		all, more = all[:pageSize], true
	}
	return list{all, more}
}

type list struct {
	Items   any  `json:"items"`
	HasMore bool `json:"has_more"`
}
