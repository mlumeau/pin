package claims

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"pin/internal/domain"
	"pin/internal/features/identity"
	"pin/internal/features/identity/export"
	"pin/internal/platform/core"
)

type Config struct {
	Enabled      bool
	Token        string
	AllowPrivate bool
}

type Dependencies interface {
	GetOwnerIdentity(ctx context.Context) (domain.Identity, error)
	GetIdentityBySubjectID(ctx context.Context, subjectID string) (domain.Identity, error)
	BaseURL(r *http.Request) string
	ActiveProfilePictureAlt(ctx context.Context, user domain.Identity) string
	AuditAttempt(ctx context.Context, actorID int, action, target string, meta map[string]string)
	AuditOutcome(ctx context.Context, actorID int, action, target string, err error, meta map[string]string)
}

type Handler struct {
	cfg  Config
	deps Dependencies
}

// NewHandler constructs a new claims handler.
func NewHandler(cfg Config, deps Dependencies) Handler {
	return Handler{cfg: cfg, deps: deps}
}

// ServeHTTP handles the machine claims API endpoint.
func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.cfg.Enabled || strings.TrimSpace(h.cfg.Token) == "" {
		http.NotFound(w, r)
		return
	}
	if !h.authorize(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	subjectID, err := subjectFromPath(r.URL.Path)
	if err != nil {
		http.Error(w, "Invalid subject", http.StatusBadRequest)
		return
	}
	view, err := parseClaimsView(r.URL.Query().Get("view"))
	if err != nil {
		http.Error(w, "Invalid view", http.StatusBadRequest)
		return
	}
	isPrivate := view == "private"

	policyMeta := h.auditMeta(r, view)
	h.deps.AuditAttempt(r.Context(), 0, "claims.policy", subjectID, policyMeta)
	if isPrivate && !h.cfg.AllowPrivate {
		policyErr := errors.New("private claims view is disabled")
		policyMeta["decision"] = "deny"
		h.deps.AuditOutcome(r.Context(), 0, "claims.policy", subjectID, policyErr, policyMeta)
		http.Error(w, "Private claims view is disabled", http.StatusForbidden)
		return
	}
	policyMeta["decision"] = "allow"
	h.deps.AuditOutcome(r.Context(), 0, "claims.policy", subjectID, nil, policyMeta)

	readMeta := h.auditMeta(r, view)
	h.deps.AuditAttempt(r.Context(), 0, "claims.read", subjectID, readMeta)
	user, err := h.deps.GetIdentityBySubjectID(r.Context(), subjectID)
	if err != nil {
		h.deps.AuditOutcome(r.Context(), 0, "claims.read", subjectID, err, readMeta)
		http.NotFound(w, r)
		return
	}
	visibleUser, customFields := identity.VisibleIdentity(user, isPrivate)
	selfURL := h.deps.BaseURL(r) + r.URL.Path
	if r.URL.RawQuery != "" {
		selfURL += "?" + r.URL.RawQuery
	}
	payload, err := export.NewHandler(claimsSource{deps: h.deps}).BuildPINC(r.Context(), r, visibleUser, customFields, view, selfURL)
	if err != nil {
		h.deps.AuditOutcome(r.Context(), 0, "claims.read", subjectID, err, readMeta)
		http.Error(w, "Failed to load claims", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		h.deps.AuditOutcome(r.Context(), 0, "claims.read", subjectID, err, readMeta)
		return
	}
	h.deps.AuditOutcome(r.Context(), 0, "claims.read", subjectID, nil, readMeta)
}

// authorize validates the request token against configured credentials.
func (h Handler) authorize(r *http.Request) bool {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		token := strings.TrimSpace(auth[7:])
		return core.SubtleCompare(token, h.cfg.Token)
	}
	if token := strings.TrimSpace(r.Header.Get("X-PIN-Claims-Token")); token != "" {
		return core.SubtleCompare(token, h.cfg.Token)
	}
	return false
}

// parseClaimsView parses the requested claims view.
func parseClaimsView(raw string) (string, error) {
	view := strings.ToLower(strings.TrimSpace(raw))
	if view == "" {
		return "public", nil
	}
	if view == "public" || view == "private" {
		return view, nil
	}
	return "", errors.New("invalid view")
}

// subjectFromPath extracts the subject ID from /api/claims/{subject_id}.
func subjectFromPath(path string) (string, error) {
	path = strings.TrimPrefix(path, "/api/claims/")
	path = strings.Trim(path, "/")
	if path == "" {
		return "", errors.New("missing subject")
	}
	subjectID, err := url.PathUnescape(path)
	if err != nil {
		return "", err
	}
	subjectID = strings.TrimSpace(subjectID)
	if subjectID == "" {
		return "", errors.New("missing subject")
	}
	return subjectID, nil
}

// auditMeta returns common audit metadata for claims API actions.
func (h Handler) auditMeta(r *http.Request, view string) map[string]string {
	client := strings.TrimSpace(r.Header.Get("X-PIN-Claims-Client"))
	if client == "" {
		client = "unknown"
	}
	return map[string]string{
		"source": "claims_api",
		"view":   view,
		"client": client,
	}
}

type claimsSource struct {
	deps Dependencies
}

// GetOwnerIdentity returns the owner identity.
func (s claimsSource) GetOwnerIdentity(ctx context.Context) (domain.Identity, error) {
	return s.deps.GetOwnerIdentity(ctx)
}

// VisibleIdentity returns the visible identity fields for the requested view.
func (s claimsSource) VisibleIdentity(user domain.Identity, isPrivate bool) (domain.Identity, map[string]string) {
	return identity.VisibleIdentity(user, isPrivate)
}

// ActiveProfilePictureAlt returns profile picture alt text for a user.
func (s claimsSource) ActiveProfilePictureAlt(ctx context.Context, user domain.Identity) string {
	return s.deps.ActiveProfilePictureAlt(ctx, user)
}

// BaseURL returns the base URL.
func (s claimsSource) BaseURL(r *http.Request) string {
	return s.deps.BaseURL(r)
}
