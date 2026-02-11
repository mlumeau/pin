package sqlitestore

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func TestListUsersPagedRejectsSortAndDirInjection(t *testing.T) {
	db := openTestDB(t)
	mustExec(t, db, `INSERT INTO user (id, role, password_hash, totp_secret) VALUES (1, 'owner', 'h1', 's1')`)
	mustExec(t, db, `INSERT INTO user (id, role, password_hash, totp_secret) VALUES (2, 'user', 'h2', 's2')`)

	users, total, err := ListUsersPaged(
		context.Background(),
		db,
		"",
		"id; DROP TABLE user;--",
		"desc; DROP TABLE identity;--",
		20,
		0,
	)
	if err != nil {
		t.Fatalf("list users paged: %v", err)
	}
	if total != 2 {
		t.Fatalf("expected total=2, got %d", total)
	}
	if len(users) != 2 {
		t.Fatalf("expected 2 users, got %d", len(users))
	}
	if users[0].ID != 1 || users[1].ID != 2 {
		t.Fatalf("expected default id ASC ordering, got ids %d then %d", users[0].ID, users[1].ID)
	}
	if got := rowCount(t, db, "user"); got != 2 {
		t.Fatalf("expected user table to remain intact (count=2), got %d", got)
	}
}

func TestListUsersPagedQueryIsParameterized(t *testing.T) {
	db := openTestDB(t)
	mustExec(t, db, `INSERT INTO user (id, role, password_hash, totp_secret) VALUES (1, 'owner', 'h1', 's1')`)
	mustExec(t, db, `INSERT INTO user (id, role, password_hash, totp_secret) VALUES (2, 'user', 'h2', 's2')`)

	users, total, err := ListUsersPaged(context.Background(), db, "' OR 1=1 --", "id", "asc", 20, 0)
	if err != nil {
		t.Fatalf("list users paged: %v", err)
	}
	if total != 0 || len(users) != 0 {
		t.Fatalf("expected no match for literal injection payload, got total=%d len=%d", total, len(users))
	}
	if got := rowCount(t, db, "user"); got != 2 {
		t.Fatalf("expected user table to remain intact (count=2), got %d", got)
	}
}

func TestListIdentitiesPagedRejectsSortAndDirInjection(t *testing.T) {
	db := openTestDB(t)
	mustExec(t, db, `INSERT INTO user (id, role, password_hash, totp_secret) VALUES (1, 'owner', 'h1', 's1')`)
	mustExec(t, db, `INSERT INTO user (id, role, password_hash, totp_secret) VALUES (2, 'user', 'h2', 's2')`)
	mustExec(t, db, `INSERT INTO identity (id, user_id, handle, email, display_name) VALUES (10, 1, 'alice', 'alice@example.com', 'Alice')`)
	mustExec(t, db, `INSERT INTO identity (id, user_id, handle, email, display_name) VALUES (11, 2, 'bob', 'bob@example.com', 'Bob')`)

	identities, total, err := ListIdentitiesPaged(
		context.Background(),
		db,
		"",
		"handle; DROP TABLE identity;--",
		"desc; DROP TABLE user;--",
		20,
		0,
	)
	if err != nil {
		t.Fatalf("list identities paged: %v", err)
	}
	if total != 2 {
		t.Fatalf("expected total=2, got %d", total)
	}
	if len(identities) != 2 {
		t.Fatalf("expected 2 identities, got %d", len(identities))
	}
	if identities[0].ID != 10 || identities[1].ID != 11 {
		t.Fatalf("expected default id ASC ordering, got ids %d then %d", identities[0].ID, identities[1].ID)
	}
	if got := rowCount(t, db, "identity"); got != 2 {
		t.Fatalf("expected identity table to remain intact (count=2), got %d", got)
	}
}

func TestListIdentitiesPagedQueryIsParameterized(t *testing.T) {
	db := openTestDB(t)
	mustExec(t, db, `INSERT INTO user (id, role, password_hash, totp_secret) VALUES (1, 'owner', 'h1', 's1')`)
	mustExec(t, db, `INSERT INTO identity (id, user_id, handle, email, display_name) VALUES (10, 1, 'alice', 'alice@example.com', 'Alice')`)

	identities, total, err := ListIdentitiesPaged(context.Background(), db, "' OR 1=1 --", "id", "asc", 20, 0)
	if err != nil {
		t.Fatalf("list identities paged: %v", err)
	}
	if total != 0 || len(identities) != 0 {
		t.Fatalf("expected no match for literal injection payload, got total=%d len=%d", total, len(identities))
	}
	if got := rowCount(t, db, "identity"); got != 1 {
		t.Fatalf("expected identity table to remain intact (count=1), got %d", got)
	}
}

func TestGetSettingsKeysAreParameterized(t *testing.T) {
	db := openTestDB(t)
	if err := SetSetting(context.Background(), db, "safe_key", "safe_value"); err != nil {
		t.Fatalf("set setting: %v", err)
	}
	if err := SetSetting(context.Background(), db, "another_key", "another_value"); err != nil {
		t.Fatalf("set setting: %v", err)
	}

	values, err := GetSettings(context.Background(), db, "safe_key", "x') OR 1=1 --")
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}
	if len(values) != 1 {
		t.Fatalf("expected one setting match, got %d", len(values))
	}
	if got := values["safe_key"]; got != "safe_value" {
		t.Fatalf("expected safe_key=safe_value, got %q", got)
	}
	if got := rowCount(t, db, "settings"); got != 4 {
		t.Fatalf("expected settings table to remain intact (count=4), got %d", got)
	}
}

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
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
	return db
}

func mustExec(t *testing.T, db *sql.DB, query string) {
	t.Helper()
	if _, err := db.Exec(query); err != nil {
		t.Fatalf("exec query failed: %v", err)
	}
}

func rowCount(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	query, ok := map[string]string{
		"user":     "SELECT COUNT(*) FROM user",
		"identity": "SELECT COUNT(*) FROM identity",
		"settings": "SELECT COUNT(*) FROM settings",
	}[table]
	if !ok {
		t.Fatalf("unsupported table %q", table)
	}

	var count int
	if err := db.QueryRow(query).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}
