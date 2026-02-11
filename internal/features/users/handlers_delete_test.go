package users

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/sessions"
	"pin/internal/config"
	"pin/internal/domain"
)

type deleteDeps struct {
	csrfToken  string
	deleteCall bool
}

func (d *deleteDeps) Config() config.Config {
	return config.Config{}
}

func (d *deleteDeps) GetSettings(ctx context.Context, keys ...string) (map[string]string, error) {
	return map[string]string{}, nil
}

func (d *deleteDeps) GetSetting(ctx context.Context, key string) (string, bool, error) {
	return "", false, nil
}

func (d *deleteDeps) SetSetting(ctx context.Context, key, value string) error {
	return nil
}

func (d *deleteDeps) SetSettings(ctx context.Context, values map[string]string) error {
	return nil
}

func (d *deleteDeps) DeleteSetting(ctx context.Context, key string) error {
	return nil
}

func (d *deleteDeps) UpdateUserTheme(ctx context.Context, userID int, themeProfile, customCSSPath, customCSSInline string) error {
	return nil
}

func (d *deleteDeps) GetOwnerUser(ctx context.Context) (domain.User, error) {
	return domain.User{}, nil
}

func (d *deleteDeps) GetSession(r *http.Request, name string) (*sessions.Session, error) {
	return &sessions.Session{Values: map[interface{}]interface{}{"csrf_token": d.csrfToken}}, nil
}

func (d *deleteDeps) EnsureCSRF(session *sessions.Session) string {
	return d.csrfToken
}

func (d *deleteDeps) ValidateCSRF(session *sessions.Session, token string) bool {
	return token == d.csrfToken && token != ""
}

func (d *deleteDeps) CurrentUser(r *http.Request) (domain.User, error) {
	return domain.User{ID: 1, Role: "admin"}, nil
}

func (d *deleteDeps) GetUserByID(ctx context.Context, id int) (domain.User, error) {
	if id == 2 {
		return domain.User{ID: 2, Role: "user"}, nil
	}
	return domain.User{}, context.Canceled
}

func (d *deleteDeps) GetIdentityByUserID(ctx context.Context, userID int) (domain.Identity, error) {
	return domain.Identity{ID: 22, UserID: userID, Handle: "target"}, nil
}

func (d *deleteDeps) DeleteUser(ctx context.Context, userID int) error {
	d.deleteCall = true
	return nil
}

func (d *deleteDeps) UpdateUser(ctx context.Context, user domain.User) error {
	return nil
}

func (d *deleteDeps) UpdateIdentity(ctx context.Context, identity domain.Identity) error {
	return nil
}

func (d *deleteDeps) CheckHandleCollision(ctx context.Context, handle string, excludeID int) error {
	return nil
}

func (d *deleteDeps) Reserved() map[string]struct{} {
	return map[string]struct{}{}
}

func (d *deleteDeps) ListDomainVerifications(ctx context.Context, identityID int) ([]domain.DomainVerification, error) {
	return nil, nil
}

func (d *deleteDeps) UpsertDomainVerification(ctx context.Context, identityID int, domainName, token string) error {
	return nil
}

func (d *deleteDeps) DeleteDomainVerification(ctx context.Context, identityID int, domainName string) error {
	return nil
}

func (d *deleteDeps) MarkDomainVerified(ctx context.Context, identityID int, domainName string) error {
	return nil
}

func (d *deleteDeps) ProtectedDomain(ctx context.Context) string {
	return ""
}

func (d *deleteDeps) RenderTemplate(w http.ResponseWriter, name string, data interface{}) error {
	return nil
}

func (d *deleteDeps) AuditAttempt(ctx context.Context, actorID int, action, target string, meta map[string]string) {
}

func (d *deleteDeps) AuditOutcome(ctx context.Context, actorID int, action, target string, err error, meta map[string]string) {
}

func TestDeleteUserRequiresCSRF(t *testing.T) {
	deps := &deleteDeps{csrfToken: "csrf-ok"}
	h := NewHandler(deps)

	req := httptest.NewRequest(http.MethodPost, "/settings/admin/users/2/delete", strings.NewReader(""))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	h.User(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}
	if deps.deleteCall {
		t.Fatalf("expected delete not to be called without csrf token")
	}
}

func TestDeleteUserRejectsInvalidCSRF(t *testing.T) {
	deps := &deleteDeps{csrfToken: "csrf-ok"}
	h := NewHandler(deps)

	req := httptest.NewRequest(http.MethodPost, "/settings/admin/users/2/delete", strings.NewReader("csrf_token=bad"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	h.User(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}
	if deps.deleteCall {
		t.Fatalf("expected delete not to be called with invalid csrf token")
	}
}

func TestDeleteUserAcceptsValidCSRF(t *testing.T) {
	deps := &deleteDeps{csrfToken: "csrf-ok"}
	h := NewHandler(deps)

	req := httptest.NewRequest(http.MethodPost, "/settings/admin/users/2/delete", strings.NewReader("csrf_token=csrf-ok"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	h.User(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("expected redirect status 302, got %d", rec.Code)
	}
	if !deps.deleteCall {
		t.Fatalf("expected delete to be called with valid csrf token")
	}
}
