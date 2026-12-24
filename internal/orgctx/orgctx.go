// Package orgctx carries the org a request works in. The org comes from the
// session or the API token, never from anything the client sends, and a missing
// org is an error, not a default.
package orgctx

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// ErrNoOrg means the context has no org. Callers fail the request rather than
// guess one.
var ErrNoOrg = errors.New("no org in context")

type key struct{}

// With returns a context that works in org.
func With(ctx context.Context, org uuid.UUID) context.Context {
	return context.WithValue(ctx, key{}, org)
}

// From returns the org, or ErrNoOrg. A nil org counts as missing.
func From(ctx context.Context) (uuid.UUID, error) {
	org, ok := ctx.Value(key{}).(uuid.UUID)
	if !ok || org == uuid.Nil {
		return uuid.Nil, ErrNoOrg
	}
	return org, nil
}
