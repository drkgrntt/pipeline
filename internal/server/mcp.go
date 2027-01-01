package server

import (
	"context"
	"time"

	"github.com/drkgrntt/appkit/mcpauth"
	"github.com/drkgrntt/appkit/oauth"
	"github.com/gofiber/fiber/v2"

	"pipeline/internal/apitokens"
	"pipeline/internal/mcp"
	"pipeline/internal/orgctx"
	"pipeline/internal/server/deps"
	"pipeline/internal/server/middleware"
)

// mountMCP adds the MCP endpoint. It is outside the session middleware, so
// every check happens here, before the protocol handler sees the request.
func mountMCP(app *fiber.App, d deps.Deps, baseURL string) {
	handler := mcp.NewHandler(mcp.Config{DB: d.DB, Location: d.Location, Now: d.Now})
	// The Origin check, bad-token limit and bearer check are appkit's mcpauth.
	serve := mcpauth.New(mcpauth.Config{
		BaseURL: baseURL,
		Now:     d.Now,
		Handler: handler,
		// A 401 points a client with no token to signing in.
		ResourceMetadata: oauth.MetadataURL(baseURL),
		Authenticate: func(ctx context.Context, secret string, now time.Time) (mcpauth.Scope, error) {
			// A token is from signing in, or an API token made by hand.
			if d.OAuth.Owns(secret) {
				grant, err := d.OAuth.Authenticate(ctx, d.DB, secret, now)
				if err != nil {
					return nil, err
				}
				return func(ctx context.Context) context.Context {
					ctx = middleware.UsageContext(ctx, d.Usage, grant.OrgID, grant.UserID)
					return mcp.WithWrite(orgctx.WithUser(orgctx.With(ctx, grant.OrgID), grant.UserID), grant.CanWrite)
				}, nil
			}
			token, err := apitokens.Authenticate(ctx, d.DB, secret, now)
			if err != nil {
				return nil, err
			}
			return func(ctx context.Context) context.Context {
				ctx = middleware.UsageContext(ctx, d.Usage, token.OrgID, token.ActorID.UUID)
				ctx = orgctx.With(ctx, token.OrgID)
				if token.ActorID.Valid {
					ctx = orgctx.WithUser(ctx, token.ActorID.UUID)
				}
				return mcp.WithWrite(ctx, token.CanWrite)
			}, nil
		},
	})
	app.Get(middleware.MCPPath, serve)
	app.Post(middleware.MCPPath, serve)
	app.Delete(middleware.MCPPath, serve)
}
