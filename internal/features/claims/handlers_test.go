package claims

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"pin/internal/domain"
)

type auditRecord struct {
	Action string
	Target string
	Meta   map[string]string
	Err    error
}

type claimsDeps struct {
	identities map[string]domain.Identity
	changes    []domain.Identity
	attempts   []auditRecord
	outcomes   []auditRecord
	listErr    error
}

func (d *claimsDeps) GetOwnerIdentity(ctx context.Context) (domain.Identity, error) {
	return domain.Identity{}, errors.New("not implemented")
}

func (d *claimsDeps) GetIdentityBySubjectID(ctx context.Context, subjectID string) (domain.Identity, error) {
	if identity, ok := d.identities[subjectID]; ok {
		return identity, nil
	}
	return domain.Identity{}, errors.New("not found")
}

func (d *claimsDeps) ListIdentities(ctx context.Context) ([]domain.Identity, error) {
	if d.listErr != nil {
		return nil, d.listErr
	}
	out := make([]domain.Identity, len(d.changes))
	copy(out, d.changes)
	return out, nil
}

func (d *claimsDeps) BaseURL(r *http.Request) string {
	return "https://pin.example"
}

func (d *claimsDeps) ActiveProfilePictureAlt(ctx context.Context, user domain.Identity) string {
	return ""
}

func cloneMeta(input map[string]string) map[string]string {
	out := map[string]string{}
	for key, value := range input {
		out[key] = value
	}
	return out
}

func (d *claimsDeps) AuditAttempt(ctx context.Context, actorID int, action, target string, meta map[string]string) {
	d.attempts = append(d.attempts, auditRecord{
		Action: action,
		Target: target,
		Meta:   cloneMeta(meta),
	})
}

func (d *claimsDeps) AuditOutcome(ctx context.Context, actorID int, action, target string, err error, meta map[string]string) {
	d.outcomes = append(d.outcomes, auditRecord{
		Action: action,
		Target: target,
		Meta:   cloneMeta(meta),
		Err:    err,
	})
}

func decodeJSONBody(t *testing.T, body []byte) map[string]interface{} {
	t.Helper()
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	return payload
}

func decodeInteropAttributes(t *testing.T, payload map[string]interface{}) map[string][]string {
	t.Helper()
	raw, ok := payload["attributes"].([]interface{})
	if !ok {
		t.Fatalf("missing interop attributes")
	}
	out := map[string][]string{}
	for _, item := range raw {
		row, ok := item.(map[string]interface{})
		if !ok {
			t.Fatalf("invalid attribute entry")
		}
		name, _ := row["name"].(string)
		if name == "" {
			continue
		}
		valuesRaw, _ := row["values"].([]interface{})
		values := make([]string, 0, len(valuesRaw))
		for _, value := range valuesRaw {
			text, ok := value.(string)
			if !ok || text == "" {
				continue
			}
			values = append(values, text)
		}
		out[name] = values
	}
	return out
}

func TestReadUnauthorized(t *testing.T) {
	handler := NewHandler(Config{Enabled: true, Token: "secret"}, &claimsDeps{})
	req := httptest.NewRequest(http.MethodGet, "/api/claims/urn:pin:subject:abc", nil)
	rec := httptest.NewRecorder()
	handler.Read(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestReadPrivateViewDeniedByPolicy(t *testing.T) {
	subjectID := "urn:pin:subject:test-123"
	deps := &claimsDeps{
		identities: map[string]domain.Identity{
			subjectID: {ID: 10, SubjectID: subjectID, Handle: "alice"},
		},
	}
	handler := NewHandler(Config{Enabled: true, Token: "secret", AllowPrivate: false}, deps)
	req := httptest.NewRequest(http.MethodGet, "/api/claims/"+url.PathEscape(subjectID)+"?view=private", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	handler.Read(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
	if len(deps.outcomes) == 0 {
		t.Fatalf("expected audit outcomes")
	}
	last := deps.outcomes[len(deps.outcomes)-1]
	if last.Action != "claims.policy" {
		t.Fatalf("expected claims.policy audit outcome, got %q", last.Action)
	}
	if last.Meta["decision"] != "deny" {
		t.Fatalf("expected deny policy decision, got %q", last.Meta["decision"])
	}
}

func TestReadClaimsBySubjectScopeFilter(t *testing.T) {
	subjectID := "urn:pin:subject:test-456"
	now := time.Date(2026, 2, 12, 12, 0, 0, 0, time.UTC)
	deps := &claimsDeps{
		identities: map[string]domain.Identity{
			subjectID: {
				ID:        22,
				SubjectID: subjectID,
				Handle:    "alice",
				Email:     "alice@example.com",
				Bio:       "Engineer",
				UpdatedAt: now,
			},
		},
	}
	handler := NewHandler(Config{Enabled: true, Token: "secret", AllowPrivate: true}, deps)
	req := httptest.NewRequest(http.MethodGet, "/api/claims/"+url.PathEscape(subjectID)+"?view=private&scope=email", nil)
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("X-PIN-Claims-Client", "default")
	rec := httptest.NewRecorder()
	handler.Read(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("expected no-store cache header, got %q", got)
	}

	payload := decodeJSONBody(t, rec.Body.Bytes())
	meta, _ := payload["meta"].(map[string]interface{})
	if meta["subject"] != subjectID {
		t.Fatalf("expected subject %q, got %#v", subjectID, meta["subject"])
	}
	if meta["view"] != "private" {
		t.Fatalf("expected private view, got %#v", meta["view"])
	}
	identityPayload, _ := payload["identity"].(map[string]interface{})
	if _, ok := identityPayload["email"]; !ok {
		t.Fatalf("expected email claim")
	}
	if _, ok := identityPayload["bio"]; ok {
		t.Fatalf("did not expect bio claim with scope=email")
	}
	if _, ok := identityPayload["handle"]; !ok {
		t.Fatalf("expected handle claim")
	}

	if len(deps.attempts) < 2 || len(deps.outcomes) < 2 {
		t.Fatalf("expected policy and read audit records")
	}
	policyOutcome := deps.outcomes[0]
	if policyOutcome.Meta["scope_requested"] != "email" {
		t.Fatalf("expected scope_requested=email, got %q", policyOutcome.Meta["scope_requested"])
	}
	if policyOutcome.Meta["scope_effective"] != "email" {
		t.Fatalf("expected scope_effective=email, got %q", policyOutcome.Meta["scope_effective"])
	}
}

func TestReadInvalidScope(t *testing.T) {
	subjectID := "urn:pin:subject:test-789"
	deps := &claimsDeps{
		identities: map[string]domain.Identity{
			subjectID: {ID: 5, SubjectID: subjectID, Handle: "alice"},
		},
	}
	handler := NewHandler(Config{Enabled: true, Token: "secret"}, deps)
	req := httptest.NewRequest(http.MethodGet, "/api/claims/"+url.PathEscape(subjectID)+"?scope=definitely_not_a_scope", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	handler.Read(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestReadEmptyScopeListInvalid(t *testing.T) {
	subjectID := "urn:pin:subject:test-empty-scope"
	deps := &claimsDeps{
		identities: map[string]domain.Identity{
			subjectID: {ID: 6, SubjectID: subjectID, Handle: "alice"},
		},
	}
	handler := NewHandler(Config{Enabled: true, Token: "secret"}, deps)
	req := httptest.NewRequest(http.MethodGet, "/api/claims/"+url.PathEscape(subjectID)+"?scope=,,", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	handler.Read(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestReadScopeForbiddenByClientPolicy(t *testing.T) {
	subjectID := "urn:pin:subject:test-abc"
	deps := &claimsDeps{
		identities: map[string]domain.Identity{
			subjectID: {ID: 7, SubjectID: subjectID, Handle: "alice", Email: "alice@example.com"},
		},
	}
	handler := NewHandler(Config{
		Enabled: true,
		ClientsJSON: `[
			{"name":"reader","token":"reader-token","scopes":["profile"],"allow_private":true}
		]`,
	}, deps)
	req := httptest.NewRequest(http.MethodGet, "/api/claims/"+url.PathEscape(subjectID)+"?view=private&scope=email", nil)
	req.Header.Set("Authorization", "Bearer reader-token")
	req.Header.Set("X-PIN-Claims-Client", "reader")
	rec := httptest.NewRecorder()
	handler.Read(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestReadExpiredToken(t *testing.T) {
	subjectID := "urn:pin:subject:test-expired"
	deps := &claimsDeps{
		identities: map[string]domain.Identity{
			subjectID: {ID: 8, SubjectID: subjectID, Handle: "alice"},
		},
	}
	handler := NewHandler(Config{
		Enabled:        true,
		Token:          "secret",
		TokenExpiresAt: time.Now().Add(-time.Hour).UTC().Format(time.RFC3339),
	}, deps)
	req := httptest.NewRequest(http.MethodGet, "/api/claims/"+url.PathEscape(subjectID), nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	handler.Read(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestReadMisconfiguredClientsJSONReturns500(t *testing.T) {
	handler := NewHandler(Config{
		Enabled:     true,
		ClientsJSON: `[{"name":"broken"}`,
	}, &claimsDeps{})
	req := httptest.NewRequest(http.MethodGet, "/api/claims/urn:pin:subject:abc", nil)
	rec := httptest.NewRecorder()
	handler.Read(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

func TestChangesForbiddenWhenSyncDisabled(t *testing.T) {
	handler := NewHandler(Config{
		Enabled: true,
		ClientsJSON: `[
			{"name":"syncer","token":"sync-token","scopes":["sync"],"allow_sync":false}
		]`,
	}, &claimsDeps{})
	req := httptest.NewRequest(http.MethodGet, "/api/claims/changes", nil)
	req.Header.Set("Authorization", "Bearer sync-token")
	req.Header.Set("X-PIN-Claims-Client", "syncer")
	rec := httptest.NewRecorder()
	handler.Changes(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestChangesPrivateViewDeniedByPolicy(t *testing.T) {
	handler := NewHandler(Config{
		Enabled: true,
		ClientsJSON: `[
			{"name":"syncer","token":"sync-token","scopes":["sync"],"allow_sync":true,"allow_private":false}
		]`,
	}, &claimsDeps{})
	req := httptest.NewRequest(http.MethodGet, "/api/claims/changes?view=private", nil)
	req.Header.Set("Authorization", "Bearer sync-token")
	req.Header.Set("X-PIN-Claims-Client", "syncer")
	rec := httptest.NewRecorder()
	handler.Changes(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestChangesReturnsIncrementalFeed(t *testing.T) {
	t0 := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	t1 := time.Date(2026, 2, 2, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 2, 3, 0, 0, 0, 0, time.UTC)
	deps := &claimsDeps{
		changes: []domain.Identity{
			{SubjectID: "urn:pin:subject:c", Handle: "c", UpdatedAt: t2},
			{SubjectID: "urn:pin:subject:a", Handle: "a", UpdatedAt: t0},
			{SubjectID: "urn:pin:subject:b", Handle: "b", UpdatedAt: t1},
		},
	}
	handler := NewHandler(Config{
		Enabled: true,
		ClientsJSON: `[
			{"name":"syncer","token":"sync-token","scopes":["profile","sync"],"allow_sync":true}
		]`,
	}, deps)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/claims/changes?since="+url.QueryEscape(t0.Format(time.RFC3339))+"&limit=1",
		nil,
	)
	req.Header.Set("Authorization", "Bearer sync-token")
	req.Header.Set("X-PIN-Claims-Client", "syncer")
	rec := httptest.NewRecorder()
	handler.Changes(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	payload := decodeJSONBody(t, rec.Body.Bytes())
	meta, _ := payload["meta"].(map[string]interface{})
	if meta["count"] != float64(1) {
		t.Fatalf("expected count 1, got %#v", meta["count"])
	}
	if meta["has_more"] != true {
		t.Fatalf("expected has_more=true, got %#v", meta["has_more"])
	}
	if meta["next_since"] != t1.Format(time.RFC3339) {
		t.Fatalf("expected next_since %q, got %#v", t1.Format(time.RFC3339), meta["next_since"])
	}
	if meta["since"] != t0.Format(time.RFC3339) {
		t.Fatalf("expected since %q, got %#v", t0.Format(time.RFC3339), meta["since"])
	}

	changes, _ := payload["changes"].([]interface{})
	if len(changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changes))
	}
	change, _ := changes[0].(map[string]interface{})
	if change["subject"] != "urn:pin:subject:b" {
		t.Fatalf("expected subject b, got %#v", change["subject"])
	}
	expectedSelf := "https://pin.example/api/claims/" + url.PathEscape("urn:pin:subject:b") + "?view=public"
	if change["self"] != expectedSelf {
		t.Fatalf("expected self %q, got %#v", expectedSelf, change["self"])
	}
	if len(deps.outcomes) == 0 || deps.outcomes[len(deps.outcomes)-1].Action != "claims.sync" {
		t.Fatalf("expected claims.sync audit outcome")
	}
}

func TestChangesInvalidSince(t *testing.T) {
	handler := NewHandler(Config{
		Enabled: true,
		ClientsJSON: `[
			{"name":"syncer","token":"sync-token","scopes":["sync"],"allow_sync":true}
		]`,
	}, &claimsDeps{})
	req := httptest.NewRequest(http.MethodGet, "/api/claims/changes?since=not-a-time", nil)
	req.Header.Set("Authorization", "Bearer sync-token")
	req.Header.Set("X-PIN-Claims-Client", "syncer")
	rec := httptest.NewRecorder()
	handler.Changes(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestChangesInvalidLimit(t *testing.T) {
	handler := NewHandler(Config{
		Enabled: true,
		ClientsJSON: `[
			{"name":"syncer","token":"sync-token","scopes":["sync"],"allow_sync":true}
		]`,
	}, &claimsDeps{})
	req := httptest.NewRequest(http.MethodGet, "/api/claims/changes?limit=0", nil)
	req.Header.Set("Authorization", "Bearer sync-token")
	req.Header.Set("X-PIN-Claims-Client", "syncer")
	rec := httptest.NewRecorder()
	handler.Changes(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestParseClientsRejectsAllowSyncWithoutSyncScope(t *testing.T) {
	_, err := parseClients(Config{
		Enabled: true,
		ClientsJSON: `[
			{"name":"syncer","token":"sync-token","scopes":["profile"],"allow_sync":true}
		]`,
	})
	if err == nil {
		t.Fatalf("expected parseClients error")
	}
}

func TestInteropLDAPReturnsAttributes(t *testing.T) {
	subjectID := "urn:pin:subject:interop-ldap"
	deps := &claimsDeps{
		identities: map[string]domain.Identity{
			subjectID: {
				ID:                  9,
				SubjectID:           subjectID,
				Handle:              "alice",
				DisplayName:         "Alice Example",
				Email:               "alice@example.com",
				Organization:        "Example Org",
				Website:             "https://alice.example.com",
				VerifiedDomainsJSON: `["example.com"]`,
				LinksJSON:           `[{"label":"home","url":"https://alice.example.com"}]`,
			},
		},
	}
	handler := NewHandler(Config{Enabled: true, Token: "secret", AllowPrivate: true}, deps)
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/claims/interop/ldap/"+url.PathEscape(subjectID)+"?view=private&scope=profile,email,verified_domains,links",
		nil,
	)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	handler.Interop(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	payload := decodeJSONBody(t, rec.Body.Bytes())
	meta, _ := payload["meta"].(map[string]interface{})
	if meta["profile"] != "ldap" {
		t.Fatalf("expected ldap profile, got %#v", meta["profile"])
	}

	attrs := decodeInteropAttributes(t, payload)
	if len(attrs["uid"]) == 0 || attrs["uid"][0] != "alice" {
		t.Fatalf("expected uid=alice, got %#v", attrs["uid"])
	}
	if len(attrs["mail"]) == 0 || attrs["mail"][0] != "alice@example.com" {
		t.Fatalf("expected mail attribute, got %#v", attrs["mail"])
	}
	if len(attrs["associatedDomain"]) == 0 || attrs["associatedDomain"][0] != "example.com" {
		t.Fatalf("expected associatedDomain, got %#v", attrs["associatedDomain"])
	}
}

func TestInteropKerberosUsesConfiguredRealm(t *testing.T) {
	subjectID := "urn:pin:subject:interop-krb"
	deps := &claimsDeps{
		identities: map[string]domain.Identity{
			subjectID: {
				ID:        10,
				SubjectID: subjectID,
				Handle:    "alice",
			},
		},
	}
	handler := NewHandler(Config{
		Enabled:       true,
		Token:         "secret",
		KerberosRealm: "EXAMPLE.COM",
	}, deps)
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/claims/interop/kerberos/"+url.PathEscape(subjectID)+"?scope=profile",
		nil,
	)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	handler.Interop(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	payload := decodeJSONBody(t, rec.Body.Bytes())
	meta, _ := payload["meta"].(map[string]interface{})
	if meta["realm"] != "EXAMPLE.COM" {
		t.Fatalf("expected realm EXAMPLE.COM, got %#v", meta["realm"])
	}
	attrs := decodeInteropAttributes(t, payload)
	if len(attrs["krbPrincipalName"]) == 0 || attrs["krbPrincipalName"][0] != "alice@EXAMPLE.COM" {
		t.Fatalf("expected krb principal, got %#v", attrs["krbPrincipalName"])
	}
}

func TestInteropUnknownProfileReturns400(t *testing.T) {
	subjectID := "urn:pin:subject:interop-unknown"
	handler := NewHandler(Config{Enabled: true, Token: "secret"}, &claimsDeps{
		identities: map[string]domain.Identity{
			subjectID: {ID: 11, SubjectID: subjectID, Handle: "alice"},
		},
	})
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/claims/interop/unsupported/"+url.PathEscape(subjectID),
		nil,
	)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	handler.Interop(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestInteropPrivateViewDeniedByPolicy(t *testing.T) {
	subjectID := "urn:pin:subject:interop-private"
	handler := NewHandler(Config{Enabled: true, Token: "secret", AllowPrivate: false}, &claimsDeps{
		identities: map[string]domain.Identity{
			subjectID: {ID: 12, SubjectID: subjectID, Handle: "alice"},
		},
	})
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/claims/interop/ldap/"+url.PathEscape(subjectID)+"?view=private",
		nil,
	)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	handler.Interop(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}
