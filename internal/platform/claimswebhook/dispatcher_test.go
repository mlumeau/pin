package claimswebhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"pin/internal/domain"
)

func TestNewDispatcherInvalidJSON(t *testing.T) {
	_, err := NewDispatcher(Config{
		Enabled:       true,
		EndpointsJSON: "[{",
	})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestNotifyIdentityChangedDeliversWebhook(t *testing.T) {
	type observed struct {
		Auth      string
		Signature string
		Body      []byte
	}
	received := make(chan observed, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received <- observed{
			Auth:      r.Header.Get("Authorization"),
			Signature: r.Header.Get("X-PIN-Webhook-Signature"),
			Body:      body,
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	dispatcher, err := NewDispatcher(Config{
		Enabled: true,
		EndpointsJSON: fmt.Sprintf(
			`[{"name":"idp","url":%q,"token":"secret-token","secret":"signing-key","max_retries":0}]`,
			server.URL,
		),
		BaseURL:        "https://pin.example",
		DefaultTimeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatalf("new dispatcher: %v", err)
	}

	dispatcher.NotifyIdentityChanged(domain.Identity{
		SubjectID: "urn:pin:subject:abc123",
		Handle:    "alice",
		UpdatedAt: time.Date(2026, 2, 12, 0, 0, 0, 0, time.UTC),
	})

	select {
	case got := <-received:
		if got.Auth != "Bearer secret-token" {
			t.Fatalf("expected auth header, got %q", got.Auth)
		}
		expectedSig := "sha256=" + signBody(got.Body, "signing-key")
		if got.Signature != expectedSig {
			t.Fatalf("expected signature %q, got %q", expectedSig, got.Signature)
		}
		var payload map[string]interface{}
		if err := json.Unmarshal(got.Body, &payload); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		if payload["event"] != "identity.changed" {
			t.Fatalf("expected identity.changed event")
		}
		change, _ := payload["change"].(map[string]interface{})
		if change["subject"] != "urn:pin:subject:abc123" {
			t.Fatalf("unexpected subject %#v", change["subject"])
		}
		expectedSelf := "https://pin.example/api/claims/urn:pin:subject:abc123?view=public"
		if change["self"] != expectedSelf {
			t.Fatalf("expected self %q, got %#v", expectedSelf, change["self"])
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for webhook")
	}
}

func TestDispatcherRetriesOnFailure(t *testing.T) {
	var attempts int32
	done := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := atomic.AddInt32(&attempts, 1)
		if count == 1 {
			http.Error(w, "temporary", http.StatusBadGateway)
			return
		}
		done <- struct{}{}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	dispatcher, err := NewDispatcher(Config{
		Enabled: true,
		EndpointsJSON: fmt.Sprintf(
			`[{"name":"idp","url":%q,"max_retries":1}]`,
			server.URL,
		),
		DefaultTimeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatalf("new dispatcher: %v", err)
	}

	dispatcher.NotifyIdentityChanged(domain.Identity{
		SubjectID: "urn:pin:subject:abc123",
		Handle:    "alice",
	})

	select {
	case <-done:
		if atomic.LoadInt32(&attempts) != 2 {
			t.Fatalf("expected 2 attempts, got %d", attempts)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for retry")
	}
}

func signBody(body []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}
