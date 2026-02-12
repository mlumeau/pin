package wiring

import (
	"context"
	"errors"
	"testing"

	"pin/internal/contracts"
	"pin/internal/domain"
)

type mockClaimsNotifier struct {
	events []domain.Identity
}

func (m *mockClaimsNotifier) NotifyIdentityChanged(identity domain.Identity) {
	m.events = append(m.events, identity)
}

type mockIdentityRepo struct {
	byID             map[int]domain.Identity
	createdID        int64
	createErr        error
	updateErr        error
	updatePrivateErr error
}

func (m *mockIdentityRepo) GetIdentityByID(ctx context.Context, id int) (domain.Identity, error) {
	identity, ok := m.byID[id]
	if !ok {
		return domain.Identity{}, errors.New("not found")
	}
	return identity, nil
}
func (m *mockIdentityRepo) GetIdentityByHandle(ctx context.Context, handle string) (domain.Identity, error) {
	return domain.Identity{}, errors.New("not implemented")
}
func (m *mockIdentityRepo) GetIdentityBySubjectID(ctx context.Context, subjectID string) (domain.Identity, error) {
	return domain.Identity{}, errors.New("not implemented")
}
func (m *mockIdentityRepo) GetIdentityByPrivateToken(ctx context.Context, token string) (domain.Identity, error) {
	return domain.Identity{}, errors.New("not implemented")
}
func (m *mockIdentityRepo) GetIdentityByUserID(ctx context.Context, userID int) (domain.Identity, error) {
	return domain.Identity{}, errors.New("not implemented")
}
func (m *mockIdentityRepo) GetOwnerIdentity(ctx context.Context) (domain.Identity, error) {
	return domain.Identity{}, errors.New("not implemented")
}
func (m *mockIdentityRepo) ListIdentities(ctx context.Context) ([]domain.Identity, error) {
	return nil, errors.New("not implemented")
}
func (m *mockIdentityRepo) ListIdentitiesPaged(ctx context.Context, query, sort, dir string, limit, offset int) ([]domain.Identity, int, error) {
	return nil, 0, errors.New("not implemented")
}
func (m *mockIdentityRepo) CreateIdentity(ctx context.Context, identity domain.Identity) (int64, error) {
	if m.createErr != nil {
		return 0, m.createErr
	}
	return m.createdID, nil
}
func (m *mockIdentityRepo) UpdateIdentity(ctx context.Context, identity domain.Identity) error {
	return m.updateErr
}
func (m *mockIdentityRepo) UpdatePrivateToken(ctx context.Context, identityID int, token string) error {
	return m.updatePrivateErr
}
func (m *mockIdentityRepo) CheckHandleCollision(ctx context.Context, handle string, excludeID int) error {
	return nil
}
func (m *mockIdentityRepo) DeleteIdentity(ctx context.Context, identityID int) error {
	return nil
}

func TestCreateIdentityNotifiesClaimsWebhook(t *testing.T) {
	repo := &mockIdentityRepo{
		createdID: 7,
		byID: map[int]domain.Identity{
			7: {ID: 7, SubjectID: "urn:pin:subject:abc", Handle: "alice"},
		},
	}
	notifier := &mockClaimsNotifier{}
	deps := Deps{
		repos:          contracts.Repos{Identities: repo},
		claimsNotifier: notifier,
	}

	if _, err := deps.CreateIdentity(context.Background(), domain.Identity{Handle: "alice"}); err != nil {
		t.Fatalf("create identity: %v", err)
	}
	if len(notifier.events) != 1 {
		t.Fatalf("expected 1 notification, got %d", len(notifier.events))
	}
	if notifier.events[0].SubjectID != "urn:pin:subject:abc" {
		t.Fatalf("unexpected subject %q", notifier.events[0].SubjectID)
	}
}

func TestUpdateIdentityNotifiesClaimsWebhook(t *testing.T) {
	repo := &mockIdentityRepo{
		byID: map[int]domain.Identity{
			11: {ID: 11, SubjectID: "urn:pin:subject:def", Handle: "bob"},
		},
	}
	notifier := &mockClaimsNotifier{}
	deps := Deps{
		repos:          contracts.Repos{Identities: repo},
		claimsNotifier: notifier,
	}

	if err := deps.UpdateIdentity(context.Background(), domain.Identity{ID: 11, Handle: "bob"}); err != nil {
		t.Fatalf("update identity: %v", err)
	}
	if len(notifier.events) != 1 {
		t.Fatalf("expected 1 notification, got %d", len(notifier.events))
	}
	if notifier.events[0].SubjectID != "urn:pin:subject:def" {
		t.Fatalf("unexpected subject %q", notifier.events[0].SubjectID)
	}
}

func TestUpdatePrivateTokenNotifiesClaimsWebhook(t *testing.T) {
	repo := &mockIdentityRepo{
		byID: map[int]domain.Identity{
			15: {ID: 15, SubjectID: "urn:pin:subject:ghi", Handle: "eve"},
		},
	}
	notifier := &mockClaimsNotifier{}
	deps := Deps{
		repos:          contracts.Repos{Identities: repo},
		claimsNotifier: notifier,
	}

	if err := deps.UpdateIdentityPrivateToken(context.Background(), 15, "private-token"); err != nil {
		t.Fatalf("update private token: %v", err)
	}
	if len(notifier.events) != 1 {
		t.Fatalf("expected 1 notification, got %d", len(notifier.events))
	}
	if notifier.events[0].SubjectID != "urn:pin:subject:ghi" {
		t.Fatalf("unexpected subject %q", notifier.events[0].SubjectID)
	}
}
