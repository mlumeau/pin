package claims

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"pin/internal/domain"
)

type auditRecord struct {
	Action  string
	Target  string
	Meta    map[string]string
	Attempt bool
	Err     error
}

type claimsDeps struct {
	identities map[string]domain.Identity
	attempts   []auditRecord
	outcomes   []auditRecord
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
		Action:  action,
		Target:  target,
		Meta:    cloneMeta(meta),
		Attempt: true,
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

func TestServeHTTPUnauthorized(t *testing.T) {
	handler := NewHandler(Config{Enabled: true, Token: "secret"}, &claimsDeps{})
	req := httptest.NewRequest(http.MethodGet, "/api/claims/urn:pin:subject:abc", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestServeHTTPPrivateViewDeniedByPolicy(t *testing.T) {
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
	handler.ServeHTTP(rec, req)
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

func TestServeHTTPClaimsBySubject(t *testing.T) {
	subjectID := "urn:pin:subject:test-456"
	deps := &claimsDeps{
		identities: map[string]domain.Identity{
			subjectID: {
				ID:        22,
				SubjectID: subjectID,
				Handle:    "alice",
				Email:     "alice@example.com",
			},
		},
	}
	handler := NewHandler(Config{Enabled: true, Token: "secret", AllowPrivate: true}, deps)
	req := httptest.NewRequest(http.MethodGet, "/api/claims/"+url.PathEscape(subjectID), nil)
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("X-PIN-Claims-Client", "keycloak-sync")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("expected no-store cache header, got %q", got)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	meta, _ := payload["meta"].(map[string]interface{})
	if meta["subject"] != subjectID {
		t.Fatalf("expected subject %q, got %#v", subjectID, meta["subject"])
	}
	if meta["view"] != "public" {
		t.Fatalf("expected public view, got %#v", meta["view"])
	}
	if len(deps.attempts) < 2 {
		t.Fatalf("expected policy/read audit attempts, got %d", len(deps.attempts))
	}
	if len(deps.outcomes) < 2 {
		t.Fatalf("expected policy/read audit outcomes, got %d", len(deps.outcomes))
	}
}
