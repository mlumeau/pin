package claims

import (
	"net/http"

	"pin/internal/platform/transport"
)

// Register registers routes and handlers.
func Register(mux *http.ServeMux, reg transport.Registrar, deps Dependencies, cfg Config) {
	register := func(pattern string, handler http.Handler) {
		reg.RegisterRoute(mux, pattern, handler)
	}
	handler := NewHandler(cfg, deps)
	register("/api/claims/changes", http.HandlerFunc(handler.Changes))
	register("/api/claims/changes/", http.HandlerFunc(handler.Changes))
	register("/api/claims/interop/", http.HandlerFunc(handler.Interop))
	register("/api/claims/", http.HandlerFunc(handler.Read))
}
