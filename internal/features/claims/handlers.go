package claims

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"pin/internal/domain"
	"pin/internal/features/identity"
	"pin/internal/features/identity/export"
	"pin/internal/platform/core"
)

type Config struct {
	Enabled        bool
	Token          string
	TokenExpiresAt string
	AllowPrivate   bool
	AllowSync      bool
	ClientsJSON    string
	KerberosRealm  string
}

type Dependencies interface {
	GetOwnerIdentity(ctx context.Context) (domain.Identity, error)
	GetIdentityBySubjectID(ctx context.Context, subjectID string) (domain.Identity, error)
	ListIdentities(ctx context.Context) ([]domain.Identity, error)
	BaseURL(r *http.Request) string
	ActiveProfilePictureAlt(ctx context.Context, user domain.Identity) string
	AuditAttempt(ctx context.Context, actorID int, action, target string, meta map[string]string)
	AuditOutcome(ctx context.Context, actorID int, action, target string, err error, meta map[string]string)
}

type Handler struct {
	cfg       Config
	deps      Dependencies
	clients   []apiClient
	configErr error
}

type apiClient struct {
	Name         string
	Token        string
	Scopes       map[string]struct{}
	AllowPrivate bool
	AllowSync    bool
	ExpiresAt    time.Time
}

type apiClientJSON struct {
	Name         string   `json:"name"`
	Token        string   `json:"token"`
	Scopes       []string `json:"scopes"`
	AllowPrivate bool     `json:"allow_private"`
	AllowSync    *bool    `json:"allow_sync,omitempty"`
	ExpiresAt    string   `json:"expires_at"`
}

// NewHandler constructs a new claims handler.
func NewHandler(cfg Config, deps Dependencies) Handler {
	clients, err := parseClients(cfg)
	return Handler{
		cfg:       cfg,
		deps:      deps,
		clients:   clients,
		configErr: err,
	}
}

// Read handles identity claims requests.
func (h Handler) Read(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.cfg.Enabled {
		http.NotFound(w, r)
		return
	}
	if h.configErr != nil {
		http.Error(w, "Claims API misconfigured", http.StatusInternalServerError)
		return
	}
	if len(h.clients) == 0 {
		http.NotFound(w, r)
		return
	}

	client, err := h.authorize(r)
	if err != nil {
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
	requestedScopes, err := parseScopeInput(r.URL.Query().Get("scope"))
	if err != nil {
		http.Error(w, "Invalid scope", http.StatusBadRequest)
		return
	}
	effectiveScopes, err := effectiveClaimScopes(client, requestedScopes)
	if err != nil {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	isPrivate := view == "private"

	policyMeta := h.auditMeta(client.Name, view, requestedScopes, effectiveScopes)
	h.deps.AuditAttempt(r.Context(), 0, "claims.policy", subjectID, policyMeta)
	if isPrivate && !client.AllowPrivate {
		policyErr := errors.New("private claims view is disabled")
		policyMeta["decision"] = "deny"
		h.deps.AuditOutcome(r.Context(), 0, "claims.policy", subjectID, policyErr, policyMeta)
		http.Error(w, "Private claims view is disabled", http.StatusForbidden)
		return
	}
	policyMeta["decision"] = "allow"
	h.deps.AuditOutcome(r.Context(), 0, "claims.policy", subjectID, nil, policyMeta)

	readMeta := h.auditMeta(client.Name, view, requestedScopes, effectiveScopes)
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
	filtered, err := filterPINCEnvelope(payload, effectiveScopes)
	if err != nil {
		h.deps.AuditOutcome(r.Context(), 0, "claims.read", subjectID, err, readMeta)
		http.Error(w, "Failed to load claims", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(filtered); err != nil {
		h.deps.AuditOutcome(r.Context(), 0, "claims.read", subjectID, err, readMeta)
		return
	}
	h.deps.AuditOutcome(r.Context(), 0, "claims.read", subjectID, nil, readMeta)
}

// Changes handles incremental identity changes feed requests.
func (h Handler) Changes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path != "/api/claims/changes" && r.URL.Path != "/api/claims/changes/" {
		http.NotFound(w, r)
		return
	}
	if !h.cfg.Enabled {
		http.NotFound(w, r)
		return
	}
	if h.configErr != nil {
		http.Error(w, "Claims API misconfigured", http.StatusInternalServerError)
		return
	}
	if len(h.clients) == 0 {
		http.NotFound(w, r)
		return
	}

	client, err := h.authorize(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if !clientCanSync(client) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	view, err := parseClaimsView(r.URL.Query().Get("view"))
	if err != nil {
		http.Error(w, "Invalid view", http.StatusBadRequest)
		return
	}
	if view == "private" && !client.AllowPrivate {
		http.Error(w, "Private claims view is disabled", http.StatusForbidden)
		return
	}
	since, err := parseSince(r.URL.Query().Get("since"))
	if err != nil {
		http.Error(w, "Invalid since parameter", http.StatusBadRequest)
		return
	}
	limit, err := parseLimit(r.URL.Query().Get("limit"), 100, 500)
	if err != nil {
		http.Error(w, "Invalid limit parameter", http.StatusBadRequest)
		return
	}

	meta := map[string]string{
		"source": "claims_api",
		"client": client.Name,
		"view":   view,
	}
	h.deps.AuditAttempt(r.Context(), 0, "claims.sync", "changes", meta)
	identities, err := h.deps.ListIdentities(r.Context())
	if err != nil {
		h.deps.AuditOutcome(r.Context(), 0, "claims.sync", "changes", err, meta)
		http.Error(w, "Failed to load changes", http.StatusInternalServerError)
		return
	}
	sort.Slice(identities, func(i, j int) bool {
		if identities[i].UpdatedAt.Equal(identities[j].UpdatedAt) {
			return identities[i].SubjectID < identities[j].SubjectID
		}
		return identities[i].UpdatedAt.Before(identities[j].UpdatedAt)
	})

	baseURL := h.deps.BaseURL(r)
	type changeEntry struct {
		Subject   string `json:"subject"`
		Handle    string `json:"handle"`
		UpdatedAt string `json:"updated_at"`
		Self      string `json:"self"`
	}
	changes := make([]changeEntry, 0, limit)
	var lastTime time.Time
	hasMore := false
	for _, item := range identities {
		if strings.TrimSpace(item.SubjectID) == "" {
			continue
		}
		if !since.IsZero() && !item.UpdatedAt.After(since) {
			continue
		}
		if len(changes) >= limit {
			hasMore = true
			break
		}
		updatedAt := ""
		if !item.UpdatedAt.IsZero() {
			lastTime = item.UpdatedAt.UTC()
			updatedAt = lastTime.Format(time.RFC3339)
		}
		selfURL := baseURL + "/api/claims/" + url.PathEscape(item.SubjectID) + "?view=" + url.QueryEscape(view)
		changes = append(changes, changeEntry{
			Subject:   item.SubjectID,
			Handle:    item.Handle,
			UpdatedAt: updatedAt,
			Self:      selfURL,
		})
	}

	nextSince := ""
	if !lastTime.IsZero() {
		nextSince = lastTime.Format(time.RFC3339)
	} else if !since.IsZero() {
		nextSince = since.UTC().Format(time.RFC3339)
	}

	response := map[string]interface{}{
		"meta": map[string]interface{}{
			"base_url":   baseURL,
			"view":       view,
			"since":      sinceOrEmpty(since),
			"next_since": nextSince,
			"count":      len(changes),
			"has_more":   hasMore,
		},
		"changes": changes,
	}

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		h.deps.AuditOutcome(r.Context(), 0, "claims.sync", "changes", err, meta)
		return
	}
	h.deps.AuditOutcome(r.Context(), 0, "claims.sync", "changes", nil, meta)
}

// Interop returns identity attributes projected for LDAP/AD/SAML/Kerberos consumers.
func (h Handler) Interop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.cfg.Enabled {
		http.NotFound(w, r)
		return
	}
	if h.configErr != nil {
		http.Error(w, "Claims API misconfigured", http.StatusInternalServerError)
		return
	}
	if len(h.clients) == 0 {
		http.NotFound(w, r)
		return
	}

	client, err := h.authorize(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	profile, subjectID, err := interopFromPath(r.URL.Path)
	if err != nil {
		http.Error(w, "Invalid interop path", http.StatusBadRequest)
		return
	}
	view, err := parseClaimsView(r.URL.Query().Get("view"))
	if err != nil {
		http.Error(w, "Invalid view", http.StatusBadRequest)
		return
	}
	requestedScopes, err := parseScopeInput(r.URL.Query().Get("scope"))
	if err != nil {
		http.Error(w, "Invalid scope", http.StatusBadRequest)
		return
	}
	effectiveScopes, err := effectiveClaimScopes(client, requestedScopes)
	if err != nil {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	isPrivate := view == "private"

	policyMeta := h.auditMeta(client.Name, view, requestedScopes, effectiveScopes)
	policyMeta["profile"] = profile
	h.deps.AuditAttempt(r.Context(), 0, "claims.policy", subjectID, policyMeta)
	if isPrivate && !client.AllowPrivate {
		policyErr := errors.New("private claims view is disabled")
		policyMeta["decision"] = "deny"
		h.deps.AuditOutcome(r.Context(), 0, "claims.policy", subjectID, policyErr, policyMeta)
		http.Error(w, "Private claims view is disabled", http.StatusForbidden)
		return
	}
	policyMeta["decision"] = "allow"
	h.deps.AuditOutcome(r.Context(), 0, "claims.policy", subjectID, nil, policyMeta)

	interopMeta := h.auditMeta(client.Name, view, requestedScopes, effectiveScopes)
	interopMeta["profile"] = profile
	h.deps.AuditAttempt(r.Context(), 0, "claims.interop", subjectID, interopMeta)

	user, err := h.deps.GetIdentityBySubjectID(r.Context(), subjectID)
	if err != nil {
		h.deps.AuditOutcome(r.Context(), 0, "claims.interop", subjectID, err, interopMeta)
		http.NotFound(w, r)
		return
	}
	visibleUser, customFields := identity.VisibleIdentity(user, isPrivate)
	selfURL := h.deps.BaseURL(r) + "/api/claims/" + url.PathEscape(subjectID) + "?view=" + url.QueryEscape(view)
	payload, err := export.NewHandler(claimsSource{deps: h.deps}).BuildPINC(r.Context(), r, visibleUser, customFields, view, selfURL)
	if err != nil {
		h.deps.AuditOutcome(r.Context(), 0, "claims.interop", subjectID, err, interopMeta)
		http.Error(w, "Failed to load claims", http.StatusInternalServerError)
		return
	}
	filtered, err := filterPINCEnvelope(payload, effectiveScopes)
	if err != nil {
		h.deps.AuditOutcome(r.Context(), 0, "claims.interop", subjectID, err, interopMeta)
		http.Error(w, "Failed to load claims", http.StatusInternalServerError)
		return
	}

	realm := resolveKerberosRealm(strings.TrimSpace(r.URL.Query().Get("realm")), h.cfg.KerberosRealm, filtered)
	attributes, resolvedRealm, err := interopAttributes(profile, filtered, realm)
	if err != nil {
		h.deps.AuditOutcome(r.Context(), 0, "claims.interop", subjectID, err, interopMeta)
		http.Error(w, "Invalid interop request", http.StatusBadRequest)
		return
	}

	metaPayload, _ := filtered["meta"].(map[string]interface{})
	subject := mapString(metaPayload, "subject")
	responseMeta := map[string]interface{}{
		"source":       "claims_api",
		"profile":      profile,
		"subject":      subject,
		"view":         view,
		"base_url":     mapString(metaPayload, "base_url"),
		"self":         mapString(metaPayload, "self"),
		"generated_at": time.Now().UTC().Format(time.RFC3339),
	}
	if profile == "kerberos" && resolvedRealm != "" {
		responseMeta["realm"] = resolvedRealm
	}
	response := map[string]interface{}{
		"meta":       responseMeta,
		"attributes": attributes,
	}

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		h.deps.AuditOutcome(r.Context(), 0, "claims.interop", subjectID, err, interopMeta)
		return
	}
	h.deps.AuditOutcome(r.Context(), 0, "claims.interop", subjectID, nil, interopMeta)
}

// authorize validates the request token against configured credentials.
func (h Handler) authorize(r *http.Request) (apiClient, error) {
	token := claimsToken(r)
	if token == "" {
		return apiClient{}, errors.New("missing token")
	}
	assertedClient := strings.TrimSpace(r.Header.Get("X-PIN-Claims-Client"))
	now := time.Now().UTC()
	expiredMatch := false
	for _, client := range h.clients {
		if !core.SubtleCompare(token, client.Token) {
			continue
		}
		if assertedClient != "" && !strings.EqualFold(assertedClient, client.Name) {
			continue
		}
		if !client.ExpiresAt.IsZero() && now.After(client.ExpiresAt) {
			expiredMatch = true
			continue
		}
		return client, nil
	}
	if expiredMatch {
		return apiClient{}, errors.New("expired token")
	}
	return apiClient{}, errors.New("unauthorized")
}

// claimsToken extracts API token from supported headers.
func claimsToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	if token := strings.TrimSpace(r.Header.Get("X-PIN-Claims-Token")); token != "" {
		return token
	}
	return ""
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

// parseSince parses RFC3339 cursor for changes feed.
func parseSince(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, err
	}
	return parsed.UTC(), nil
}

// parseLimit parses optional integer limit with defaults.
func parseLimit(raw string, fallback int, max int) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback, nil
	}
	limit, err := strconv.Atoi(raw)
	if err != nil {
		return 0, err
	}
	if limit <= 0 {
		return 0, errors.New("limit must be positive")
	}
	if limit > max {
		limit = max
	}
	return limit, nil
}

// sinceOrEmpty formats time as RFC3339 or empty string when zero.
func sinceOrEmpty(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

// auditMeta returns common audit metadata for claims API actions.
func (h Handler) auditMeta(client string, view string, requestedScopes []string, effectiveScopes map[string]struct{}) map[string]string {
	requested := append([]string(nil), requestedScopes...)
	sort.Strings(requested)
	effective := sortedScopeNames(effectiveScopes)
	return map[string]string{
		"source":          "claims_api",
		"view":            view,
		"client":          client,
		"scope_requested": strings.Join(requested, " "),
		"scope_effective": strings.Join(effective, " "),
	}
}

// parseClients parses claims API clients from config.
func parseClients(cfg Config) ([]apiClient, error) {
	clients := []apiClient{}
	if token := strings.TrimSpace(cfg.Token); token != "" {
		expiry, err := parseOptionalExpiry(cfg.TokenExpiresAt)
		if err != nil {
			return nil, err
		}
		clients = append(clients, apiClient{
			Name:         "default",
			Token:        token,
			Scopes:       map[string]struct{}{"all": {}, "sync": {}},
			AllowPrivate: cfg.AllowPrivate,
			AllowSync:    cfg.AllowSync,
			ExpiresAt:    expiry,
		})
	}
	if strings.TrimSpace(cfg.ClientsJSON) == "" {
		return clients, nil
	}

	var parsed []apiClientJSON
	if err := json.Unmarshal([]byte(cfg.ClientsJSON), &parsed); err != nil {
		return nil, err
	}

	knownClientNames := map[string]struct{}{}
	for _, existing := range clients {
		knownClientNames[strings.ToLower(existing.Name)] = struct{}{}
	}
	for _, row := range parsed {
		name := strings.TrimSpace(row.Name)
		token := strings.TrimSpace(row.Token)
		if name == "" || token == "" {
			continue
		}
		nameKey := strings.ToLower(name)
		if _, exists := knownClientNames[nameKey]; exists {
			return nil, fmt.Errorf("duplicate claims api client name %q", name)
		}
		scopeSet, err := parseClientScopes(row.Scopes)
		if err != nil {
			return nil, fmt.Errorf("invalid scopes for client %q: %w", name, err)
		}
		allowSync := false
		if row.AllowSync != nil {
			allowSync = *row.AllowSync
		}
		if allowSync && !(hasScope(scopeSet, "sync") || hasScope(scopeSet, "all")) {
			return nil, fmt.Errorf("client %q has allow_sync=true but no sync scope", name)
		}
		expiry, err := parseOptionalExpiry(row.ExpiresAt)
		if err != nil {
			return nil, fmt.Errorf("invalid expires_at for client %q: %w", name, err)
		}
		clients = append(clients, apiClient{
			Name:         name,
			Token:        token,
			Scopes:       scopeSet,
			AllowPrivate: row.AllowPrivate,
			AllowSync:    allowSync,
			ExpiresAt:    expiry,
		})
		knownClientNames[nameKey] = struct{}{}
	}
	return clients, nil
}

// parseClientScopes parses configured client scopes and returns scope set.
func parseClientScopes(scopes []string) (map[string]struct{}, error) {
	raw := strings.TrimSpace(strings.Join(scopes, " "))
	if raw == "" {
		return map[string]struct{}{"profile": {}}, nil
	}
	parsed, err := parseScopeInput(raw)
	if err != nil {
		return nil, err
	}
	if len(parsed) == 0 {
		return map[string]struct{}{"profile": {}}, nil
	}
	scopeSet := map[string]struct{}{}
	for _, scope := range parsed {
		scopeSet[scope] = struct{}{}
	}
	return scopeSet, nil
}

// parseOptionalExpiry parses optional RFC3339 token expiry timestamp.
func parseOptionalExpiry(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, err
	}
	return parsed.UTC(), nil
}

var knownClaimScopes = map[string]struct{}{
	"profile":          {},
	"email":            {},
	"phone":            {},
	"address":          {},
	"location":         {},
	"links":            {},
	"social":           {},
	"wallets":          {},
	"public_keys":      {},
	"verified_domains": {},
	"custom_fields":    {},
	"atproto":          {},
	"all":              {},
	"sync":             {},
}

var claimScopeToIdentityKeys = map[string][]string{
	"profile": {
		"bio",
		"organization",
		"job_title",
		"birthdate",
		"languages",
		"website",
		"pronouns",
		"timezone",
		"profile_image",
		"profile_image_alt",
	},
	"email":            {"email"},
	"phone":            {"phone"},
	"address":          {"address"},
	"location":         {"location"},
	"links":            {"links"},
	"social":           {"social"},
	"wallets":          {"wallets"},
	"public_keys":      {"public_keys"},
	"verified_domains": {"verified_domains"},
	"custom_fields":    {"custom_fields"},
	"atproto":          {"atproto_handle", "atproto_did"},
}

// parseScopeInput parses scopes from comma/space separated input.
func parseScopeInput(raw string) ([]string, error) {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return nil, nil
	}
	raw = strings.ReplaceAll(raw, ",", " ")
	parts := strings.Fields(raw)
	if len(parts) == 0 {
		return nil, errors.New("empty scope list")
	}
	out := make([]string, 0, len(parts))
	seen := map[string]struct{}{}
	for _, scope := range parts {
		scope = strings.TrimSpace(scope)
		if scope == "" {
			continue
		}
		if _, ok := knownClaimScopes[scope]; !ok {
			return nil, fmt.Errorf("unknown scope %q", scope)
		}
		if _, ok := seen[scope]; ok {
			continue
		}
		seen[scope] = struct{}{}
		out = append(out, scope)
	}
	return out, nil
}

// effectiveClaimScopes resolves requested scopes against client policy.
func effectiveClaimScopes(client apiClient, requested []string) (map[string]struct{}, error) {
	allowedAll := hasScope(client.Scopes, "all")
	effective := map[string]struct{}{}
	if len(requested) == 0 {
		if allowedAll {
			effective["all"] = struct{}{}
			return effective, nil
		}
		for scope := range client.Scopes {
			if scope == "sync" {
				continue
			}
			effective[scope] = struct{}{}
		}
		if len(effective) == 0 {
			return nil, errors.New("no permitted scopes")
		}
		return effective, nil
	}
	for _, scope := range requested {
		if scope == "sync" {
			continue
		}
		if scope == "all" {
			if allowedAll {
				effective["all"] = struct{}{}
				return effective, nil
			}
			continue
		}
		if allowedAll || hasScope(client.Scopes, scope) {
			effective[scope] = struct{}{}
		}
	}
	if len(effective) == 0 {
		return nil, errors.New("no permitted scopes")
	}
	return effective, nil
}

// clientCanSync reports whether client may access the changes feed.
func clientCanSync(client apiClient) bool {
	if !client.AllowSync {
		return false
	}
	return hasScope(client.Scopes, "sync") || hasScope(client.Scopes, "all")
}

// hasScope reports whether a scope is present in the scope set.
func hasScope(scopes map[string]struct{}, scope string) bool {
	scope = strings.TrimSpace(strings.ToLower(scope))
	_, ok := scopes[scope]
	return ok
}

// sortedScopeNames returns sorted scope names from a scope set.
func sortedScopeNames(scopes map[string]struct{}) []string {
	if len(scopes) == 0 {
		return nil
	}
	out := make([]string, 0, len(scopes))
	for scope := range scopes {
		out = append(out, scope)
	}
	sort.Strings(out)
	return out
}

// filterPINCEnvelope filters identity fields in a PINC payload by allowed scopes.
func filterPINCEnvelope(payload interface{}, scopes map[string]struct{}) (map[string]interface{}, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	var envelope map[string]interface{}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, err
	}
	identityPayload, _ := envelope["identity"].(map[string]interface{})
	if len(identityPayload) == 0 {
		return envelope, nil
	}
	if hasScope(scopes, "all") {
		return envelope, nil
	}

	always := map[string]struct{}{
		"handle":       {},
		"display_name": {},
		"url":          {},
		"updated_at":   {},
	}
	allowed := map[string]struct{}{}
	for key := range always {
		allowed[key] = struct{}{}
	}
	for scope := range scopes {
		for _, key := range claimScopeToIdentityKeys[scope] {
			allowed[key] = struct{}{}
		}
	}
	filtered := map[string]interface{}{}
	for key, value := range identityPayload {
		if _, ok := allowed[key]; ok {
			filtered[key] = value
		}
	}
	envelope["identity"] = filtered
	return envelope, nil
}

var knownInteropProfiles = map[string]struct{}{
	"ldap":     {},
	"ad":       {},
	"saml":     {},
	"kerberos": {},
}

type interopAttribute struct {
	Name   string   `json:"name"`
	Values []string `json:"values"`
}

// interopFromPath extracts the interop profile and subject ID from /api/claims/interop/{profile}/{subject_id}.
func interopFromPath(path string) (string, string, error) {
	path = strings.TrimPrefix(path, "/api/claims/interop/")
	path = strings.Trim(path, "/")
	if path == "" {
		return "", "", errors.New("missing interop path")
	}
	parts := strings.SplitN(path, "/", 2)
	if len(parts) != 2 {
		return "", "", errors.New("missing subject")
	}
	profile := strings.ToLower(strings.TrimSpace(parts[0]))
	if _, ok := knownInteropProfiles[profile]; !ok {
		return "", "", errors.New("unknown profile")
	}
	subjectID, err := url.PathUnescape(strings.TrimSpace(parts[1]))
	if err != nil {
		return "", "", err
	}
	subjectID = strings.TrimSpace(subjectID)
	if subjectID == "" {
		return "", "", errors.New("missing subject")
	}
	return profile, subjectID, nil
}

// interopAttributes builds a deterministic interop attribute list for a protocol profile.
func interopAttributes(profile string, envelope map[string]interface{}, kerberosRealm string) ([]interopAttribute, string, error) {
	meta, _ := envelope["meta"].(map[string]interface{})
	identityPayload, _ := envelope["identity"].(map[string]interface{})

	subject := mapString(meta, "subject")
	handle := mapString(identityPayload, "handle")
	displayName := mapString(identityPayload, "display_name")
	email := mapString(identityPayload, "email")
	phone := mapString(identityPayload, "phone")
	address := mapString(identityPayload, "address")
	location := mapString(identityPayload, "location")
	organization := mapString(identityPayload, "organization")
	jobTitle := mapString(identityPayload, "job_title")
	language := mapString(identityPayload, "languages")
	website := mapString(identityPayload, "website")
	verifiedDomains := mapStringSlice(identityPayload, "verified_domains")
	linkURLs := linkURLValues(identityPayload)

	attrs := map[string][]string{}
	switch profile {
	case "ldap":
		addInteropValues(attrs, "pinSubject", subject)
		addInteropValues(attrs, "uid", handle)
		addInteropValues(attrs, "cn", displayName)
		addInteropValues(attrs, "displayName", displayName)
		addInteropValues(attrs, "mail", email)
		addInteropValues(attrs, "telephoneNumber", phone)
		addInteropValues(attrs, "streetAddress", address)
		addInteropValues(attrs, "l", location)
		addInteropValues(attrs, "o", organization)
		addInteropValues(attrs, "title", jobTitle)
		addInteropValues(attrs, "preferredLanguage", language)
		addInteropValues(attrs, "labeledURI", append([]string{website}, linkURLs...)...)
		addInteropValues(attrs, "associatedDomain", verifiedDomains...)
	case "ad":
		addInteropValues(attrs, "pinSubject", subject)
		addInteropValues(attrs, "sAMAccountName", handle)
		addInteropValues(attrs, "displayName", displayName)
		addInteropValues(attrs, "mail", email)
		addInteropValues(attrs, "telephoneNumber", phone)
		addInteropValues(attrs, "streetAddress", address)
		addInteropValues(attrs, "l", location)
		addInteropValues(attrs, "company", organization)
		addInteropValues(attrs, "title", jobTitle)
		addInteropValues(attrs, "preferredLanguage", language)
		addInteropValues(attrs, "wWWHomePage", website)
		if email != "" {
			addInteropValues(attrs, "proxyAddresses", "SMTP:"+email)
		}
		addInteropValues(attrs, "userPrincipalName", chooseUPN(email, handle, verifiedDomains))
	case "saml":
		addInteropValues(attrs, "sub", subject)
		addInteropValues(attrs, "NameID", subject)
		addInteropValues(attrs, "uid", handle)
		addInteropValues(attrs, "displayName", displayName)
		addInteropValues(attrs, "mail", email)
		addInteropValues(attrs, "telephoneNumber", phone)
		addInteropValues(attrs, "streetAddress", address)
		addInteropValues(attrs, "locality", location)
		addInteropValues(attrs, "organization", organization)
		addInteropValues(attrs, "title", jobTitle)
		addInteropValues(attrs, "preferredLanguage", language)
		addInteropValues(attrs, "website", website)
		addInteropValues(attrs, "urn:oid:0.9.2342.19200300.100.1.1", handle)
		addInteropValues(attrs, "urn:oid:2.16.840.1.113730.3.1.241", displayName)
		addInteropValues(attrs, "urn:oid:0.9.2342.19200300.100.1.3", email)
		addInteropValues(attrs, "urn:oid:2.5.4.20", phone)
		addInteropValues(attrs, "urn:oid:2.5.4.9", address)
		addInteropValues(attrs, "urn:oid:2.5.4.7", location)
		addInteropValues(attrs, "urn:oid:2.5.4.10", organization)
		addInteropValues(attrs, "urn:oid:2.5.4.12", jobTitle)
	case "kerberos":
		resolvedRealm := kerberosRealm
		if resolvedRealm == "" {
			resolvedRealm = resolveKerberosRealm("", "", envelope)
		}
		if resolvedRealm == "" {
			return nil, "", errors.New("kerberos realm not resolvable")
		}
		addInteropValues(attrs, "pinSubject", subject)
		addInteropValues(attrs, "krbRealm", resolvedRealm)
		addInteropValues(attrs, "krbCanonicalName", handle)
		if handle != "" {
			addInteropValues(attrs, "krbPrincipalName", handle+"@"+resolvedRealm)
			addInteropValues(attrs, "userPrincipalName", handle+"@"+strings.ToLower(resolvedRealm))
		}
		addInteropValues(attrs, "mail", email)
		return flattenInteropAttributes(attrs), resolvedRealm, nil
	default:
		return nil, "", errors.New("unsupported profile")
	}

	return flattenInteropAttributes(attrs), "", nil
}

// resolveKerberosRealm resolves Kerberos realm using explicit override, config, or identity/base URL hints.
func resolveKerberosRealm(explicit string, configured string, envelope map[string]interface{}) string {
	if realm := sanitizeRealm(explicit); realm != "" {
		return realm
	}
	if realm := sanitizeRealm(configured); realm != "" {
		return realm
	}

	identityPayload, _ := envelope["identity"].(map[string]interface{})
	email := mapString(identityPayload, "email")
	if at := strings.LastIndex(email, "@"); at > 0 && at < len(email)-1 {
		if realm := sanitizeRealm(email[at+1:]); realm != "" {
			return realm
		}
	}
	domains := mapStringSlice(identityPayload, "verified_domains")
	if len(domains) > 0 {
		if realm := sanitizeRealm(domains[0]); realm != "" {
			return realm
		}
	}

	meta, _ := envelope["meta"].(map[string]interface{})
	baseURL := strings.TrimSpace(mapString(meta, "base_url"))
	if baseURL != "" {
		parsed, err := url.Parse(baseURL)
		if err == nil {
			if realm := sanitizeRealm(parsed.Hostname()); realm != "" {
				return realm
			}
		}
	}
	return ""
}

// sanitizeRealm normalizes a Kerberos realm candidate.
func sanitizeRealm(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, ".")
	if value == "" {
		return ""
	}
	return strings.ToUpper(value)
}

// chooseUPN derives an AD-compatible user principal name.
func chooseUPN(email string, handle string, verifiedDomains []string) string {
	if strings.TrimSpace(email) != "" {
		return strings.TrimSpace(email)
	}
	if strings.TrimSpace(handle) == "" {
		return ""
	}
	if len(verifiedDomains) > 0 && strings.TrimSpace(verifiedDomains[0]) != "" {
		return strings.TrimSpace(handle) + "@" + strings.TrimSpace(verifiedDomains[0])
	}
	return ""
}

// mapString returns a trimmed string value from a generic map.
func mapString(values map[string]interface{}, key string) string {
	if len(values) == 0 {
		return ""
	}
	raw, ok := values[key]
	if !ok {
		return ""
	}
	text, ok := raw.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(text)
}

// mapStringSlice returns trimmed string values from a []interface{} map entry.
func mapStringSlice(values map[string]interface{}, key string) []string {
	if len(values) == 0 {
		return nil
	}
	raw, ok := values[key]
	if !ok {
		return nil
	}
	list, ok := raw.([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	seen := map[string]struct{}{}
	for _, item := range list {
		text, ok := item.(string)
		if !ok {
			continue
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		if _, exists := seen[text]; exists {
			continue
		}
		seen[text] = struct{}{}
		out = append(out, text)
	}
	return out
}

// linkURLValues extracts URL strings from identity.links payload entries.
func linkURLValues(identityPayload map[string]interface{}) []string {
	raw, ok := identityPayload["links"]
	if !ok {
		return nil
	}
	entries, ok := raw.([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(entries))
	seen := map[string]struct{}{}
	for _, entry := range entries {
		link, ok := entry.(map[string]interface{})
		if !ok {
			continue
		}
		urlValue := mapString(link, "url")
		if urlValue == "" {
			continue
		}
		if _, exists := seen[urlValue]; exists {
			continue
		}
		seen[urlValue] = struct{}{}
		out = append(out, urlValue)
	}
	return out
}

// addInteropValues appends non-empty unique values to a named attribute.
func addInteropValues(attrs map[string][]string, name string, values ...string) {
	name = strings.TrimSpace(name)
	if name == "" || len(values) == 0 {
		return
	}
	existing := attrs[name]
	seen := map[string]struct{}{}
	for _, value := range existing {
		seen[value] = struct{}{}
	}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		existing = append(existing, value)
	}
	if len(existing) == 0 {
		return
	}
	sort.Strings(existing)
	attrs[name] = existing
}

// flattenInteropAttributes converts the map to a sorted attribute list.
func flattenInteropAttributes(values map[string][]string) []interopAttribute {
	if len(values) == 0 {
		return nil
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]interopAttribute, 0, len(keys))
	for _, key := range keys {
		out = append(out, interopAttribute{
			Name:   key,
			Values: values[key],
		})
	}
	return out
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
