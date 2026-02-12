package sqlitestore

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
	"pin/internal/domain"
)

func TestCreateIdentityAssignsSubjectIDAndLookupBySubject(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	if err := InitDB(db); err != nil {
		t.Fatalf("init db: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO user (id, role, password_hash, totp_secret) VALUES (1, 'user', 'h', 's')`); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	identityID, err := CreateIdentity(context.Background(), db, domain.Identity{
		UserID: 1,
		Handle: "alice",
	})
	if err != nil {
		t.Fatalf("create identity: %v", err)
	}
	created, err := GetIdentityByID(context.Background(), db, int(identityID))
	if err != nil {
		t.Fatalf("get identity by id: %v", err)
	}
	if created.SubjectID == "" {
		t.Fatalf("expected subject_id to be assigned")
	}

	bySubject, err := GetIdentityBySubjectID(context.Background(), db, created.SubjectID)
	if err != nil {
		t.Fatalf("get identity by subject_id: %v", err)
	}
	if bySubject.ID != created.ID {
		t.Fatalf("expected identity id %d, got %d", created.ID, bySubject.ID)
	}
}

func TestUpdateIdentityDoesNotChangeSubjectID(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	if err := InitDB(db); err != nil {
		t.Fatalf("init db: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO user (id, role, password_hash, totp_secret) VALUES (1, 'user', 'h', 's')`); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	identityID, err := CreateIdentity(context.Background(), db, domain.Identity{
		UserID: 1,
		Handle: "alice",
	})
	if err != nil {
		t.Fatalf("create identity: %v", err)
	}
	created, err := GetIdentityByID(context.Background(), db, int(identityID))
	if err != nil {
		t.Fatalf("get identity: %v", err)
	}
	before := created.SubjectID
	created.Handle = "alice-updated"
	if err := UpdateIdentity(context.Background(), db, created); err != nil {
		t.Fatalf("update identity: %v", err)
	}
	updated, err := GetIdentityByID(context.Background(), db, int(identityID))
	if err != nil {
		t.Fatalf("get updated identity: %v", err)
	}
	if updated.SubjectID != before {
		t.Fatalf("expected immutable subject_id, got %q then %q", before, updated.SubjectID)
	}
}
