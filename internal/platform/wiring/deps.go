package wiring

import (
	"context"
	"time"

	"pin/internal/contracts"
	"pin/internal/domain"
	"pin/internal/platform/claimswebhook"
	pinserver "pin/internal/platform/server"
)

type Deps struct {
	srv            *pinserver.Server
	repos          contracts.Repos
	claimsNotifier claimsChangeNotifier
}

type claimsChangeNotifier interface {
	NotifyIdentityChanged(identity domain.Identity)
}

// NewDeps constructs a new deps.
func NewDeps(srv *pinserver.Server) Deps {
	deps := Deps{srv: srv, repos: srv.Repos()}
	cfg := srv.Config()

	dispatcher, err := claimswebhook.NewDispatcher(claimswebhook.Config{
		Enabled:        cfg.ClaimsAPIEnabled,
		EndpointsJSON:  cfg.ClaimsAPIWebhooksJSON,
		BaseURL:        cfg.BaseURL,
		DefaultTimeout: time.Duration(cfg.ClaimsAPIWebhookTimeoutMS) * time.Millisecond,
		AuditAttempt: func(ctx context.Context, action, target string, meta map[string]string) {
			srv.AuditAttempt(ctx, 0, action, target, meta)
		},
		AuditOutcome: func(ctx context.Context, action, target string, err error, meta map[string]string) {
			srv.AuditOutcome(ctx, 0, action, target, err, meta)
		},
	})
	if err != nil {
		srv.AuditOutcome(context.Background(), 0, "claims.webhook.config", "startup", err, map[string]string{
			"source": "claims_api",
		})
		return deps
	}

	deps.claimsNotifier = dispatcher
	return deps
}
