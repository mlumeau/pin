package audit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pin/internal/domain"
)

type auditDeps struct {
	current  domain.User
	pageLogs []domain.AuditLog
	allLogs  []domain.AuditLog
}

func (d auditDeps) CurrentUser(r *http.Request) (domain.User, error) {
	return d.current, nil
}

func (d auditDeps) ListAuditLogs(ctx context.Context, limit, offset int) ([]domain.AuditLog, error) {
	return d.pageLogs, nil
}

func (d auditDeps) ListAllAuditLogs(ctx context.Context) ([]domain.AuditLog, error) {
	return d.allLogs, nil
}

func TestDownloadSanitizesFormatForFilename(t *testing.T) {
	deps := auditDeps{
		current: domain.User{Role: "admin"},
		allLogs: []domain.AuditLog{
			{
				ID:        1,
				Action:    "user.login",
				ActorName: "alice",
				Target:    "session",
				CreatedAt: time.Date(2026, 2, 11, 10, 0, 0, 0, time.UTC),
			},
		},
	}
	h := NewHandler(deps)
	req := httptest.NewRequest(http.MethodGet, "/settings/admin/audit-log/download?scope=all&format=%0d%0aX-Test:injected", nil)
	rec := httptest.NewRecorder()

	h.Download(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	got := rec.Header().Get("Content-Disposition")
	want := "attachment; filename=audit-log-all.csv"
	if got != want {
		t.Fatalf("expected content-disposition %q, got %q", want, got)
	}
	if strings.ContainsAny(got, "\r\n") {
		t.Fatalf("expected sanitized content-disposition header, got %q", got)
	}
}

func TestDownloadDefaultsUnknownScopeToPage(t *testing.T) {
	deps := auditDeps{
		current: domain.User{Role: "owner"},
		pageLogs: []domain.AuditLog{
			{
				ID:        1,
				Action:    "user.login",
				ActorName: "alice",
				Target:    "session",
				CreatedAt: time.Date(2026, 2, 11, 10, 0, 0, 0, time.UTC),
			},
		},
		allLogs: []domain.AuditLog{
			{
				ID:        2,
				Action:    "user.update",
				ActorName: "bob",
				Target:    "profile",
				CreatedAt: time.Date(2026, 2, 11, 11, 0, 0, 0, time.UTC),
			},
		},
	}
	h := NewHandler(deps)
	req := httptest.NewRequest(http.MethodGet, "/settings/admin/audit-log/download?scope=unexpected&format=json", nil)
	rec := httptest.NewRecorder()

	h.Download(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	got := rec.Header().Get("Content-Disposition")
	want := "attachment; filename=audit-log-page.json"
	if got != want {
		t.Fatalf("expected content-disposition %q, got %q", want, got)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"ID":1`) || strings.Contains(body, `"ID":2`) {
		t.Fatalf("expected page logs only, body=%q", body)
	}
}
