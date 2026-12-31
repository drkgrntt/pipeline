// Package apitokens holds the bearer tokens that let MCP clients in. The store
// is appkit's orgkeys; this file names the app's token prefix.
package apitokens

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"

	"github.com/drkgrntt/appkit/apikey"
	"github.com/drkgrntt/appkit/apikey/orgkeys"
)

// ErrNoToken means the token is unknown or revoked.
var ErrNoToken = apikey.ErrNoToken

// Token is one token's record. The token itself is not kept.
type Token = orgkeys.Token

var store = orgkeys.New("pipeline_")

// Create makes a token for the context's org, recorded as made by createdBy
// (uuid.Nil for none), and returns it. This is the only time it can be read.
func Create(ctx context.Context, db *sql.DB, name string, canWrite bool, createdBy uuid.UUID) (string, error) {
	return store.Create(ctx, db, name, canWrite, createdBy)
}

// List returns tokens, live ones first, newest first.
func List(ctx context.Context, db *sql.DB) ([]Token, error) { return store.List(ctx, db) }

// Get returns one token.
func Get(ctx context.Context, db *sql.DB, id uuid.UUID) (Token, error) {
	return store.Get(ctx, db, id)
}

// Revoke turns a token off for good. Revoking twice keeps the first time.
func Revoke(ctx context.Context, db *sql.DB, id uuid.UUID, now time.Time) error {
	return store.Revoke(ctx, db, id, now)
}

// RevokeCreatedBy revokes the org's live tokens that createdBy made, inside the
// caller's transaction, and returns how many it revoked.
func RevokeCreatedBy(ctx context.Context, tx *sql.Tx, org, createdBy uuid.UUID) (int, error) {
	return store.RevokeCreatedBy(ctx, tx, org, createdBy)
}

// Authenticate returns the live token matching secret, or ErrNoToken. The token
// decides the org.
func Authenticate(ctx context.Context, db *sql.DB, secret string, now time.Time) (Token, error) {
	return store.Authenticate(ctx, db, secret, now)
}
