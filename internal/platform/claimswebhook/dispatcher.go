package claimswebhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"pin/internal/domain"
)

const (
	defaultQueueSize    = 256
	defaultMaxRetries   = 2
	maxRetriesLimit     = 5
	defaultWebhookAgent = "pin-claims-webhook/1.0"
)

type auditAttemptFunc func(ctx context.Context, action, target string, meta map[string]string)
type auditOutcomeFunc func(ctx context.Context, action, target string, err error, meta map[string]string)

// Config defines claims webhook dispatcher settings.
type Config struct {
	Enabled        bool
	EndpointsJSON  string
	BaseURL        string
	DefaultTimeout time.Duration
	UserAgent      string
	Client         *http.Client
	AuditAttempt   auditAttemptFunc
	AuditOutcome   auditOutcomeFunc
}

type endpoint struct {
	Name       string
	URL        string
	Token      string
	Secret     string
	Timeout    time.Duration
	MaxRetries int
}

type endpointJSON struct {
	Name       string `json:"name"`
	URL        string `json:"url"`
	Token      string `json:"token,omitempty"`
	Secret     string `json:"secret,omitempty"`
	TimeoutMS  int    `json:"timeout_ms,omitempty"`
	MaxRetries int    `json:"max_retries,omitempty"`
}

type payload struct {
	Event  string        `json:"event"`
	Meta   payloadMeta   `json:"meta"`
	Change payloadChange `json:"change"`
}

type payloadMeta struct {
	BaseURL string `json:"base_url,omitempty"`
	SentAt  string `json:"sent_at"`
}

type payloadChange struct {
	Subject   string `json:"subject"`
	Handle    string `json:"handle"`
	UpdatedAt string `json:"updated_at"`
	Self      string `json:"self,omitempty"`
}

// Dispatcher asynchronously delivers identity change notifications to configured webhooks.
type Dispatcher struct {
	enabled      bool
	baseURL      string
	endpoints    []endpoint
	queue        chan domain.Identity
	client       *http.Client
	userAgent    string
	auditAttempt auditAttemptFunc
	auditOutcome auditOutcomeFunc
}

// NewDispatcher creates and starts a claims webhook dispatcher.
func NewDispatcher(cfg Config) (*Dispatcher, error) {
	if !cfg.Enabled || strings.TrimSpace(cfg.EndpointsJSON) == "" {
		return &Dispatcher{}, nil
	}

	defaultTimeout := cfg.DefaultTimeout
	if defaultTimeout <= 0 {
		defaultTimeout = 5 * time.Second
	}
	endpoints, err := parseEndpoints(cfg.EndpointsJSON, defaultTimeout)
	if err != nil {
		return nil, err
	}
	if len(endpoints) == 0 {
		return &Dispatcher{}, nil
	}

	client := cfg.Client
	if client == nil {
		client = &http.Client{}
	}
	userAgent := strings.TrimSpace(cfg.UserAgent)
	if userAgent == "" {
		userAgent = defaultWebhookAgent
	}

	dispatcher := &Dispatcher{
		enabled:      true,
		baseURL:      strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/"),
		endpoints:    endpoints,
		queue:        make(chan domain.Identity, defaultQueueSize),
		client:       client,
		userAgent:    userAgent,
		auditAttempt: cfg.AuditAttempt,
		auditOutcome: cfg.AuditOutcome,
	}
	go dispatcher.run()
	return dispatcher, nil
}

// NotifyIdentityChanged queues a change notification for asynchronous webhook delivery.
func (d *Dispatcher) NotifyIdentityChanged(identity domain.Identity) {
	if !d.enabled || strings.TrimSpace(identity.SubjectID) == "" {
		return
	}
	select {
	case d.queue <- identity:
	default:
		d.auditDeliveryOutcome(
			context.Background(),
			"claims.webhook.queue",
			"dropped",
			errors.New("claims webhook queue full"),
			map[string]string{
				"source":  "claims_api",
				"event":   "identity.changed",
				"subject": identity.SubjectID,
				"handle":  identity.Handle,
			},
		)
	}
}

func (d *Dispatcher) run() {
	for identity := range d.queue {
		d.deliverIdentity(identity)
	}
}

func (d *Dispatcher) deliverIdentity(identity domain.Identity) {
	for _, endpoint := range d.endpoints {
		meta := map[string]string{
			"source":   "claims_api",
			"event":    "identity.changed",
			"webhook":  endpoint.Name,
			"subject":  identity.SubjectID,
			"handle":   identity.Handle,
			"endpoint": endpoint.URL,
		}
		d.auditDeliveryAttempt(context.Background(), "claims.webhook.deliver", endpoint.Name, meta)
		err := d.deliverWithRetry(endpoint, identity)
		d.auditDeliveryOutcome(context.Background(), "claims.webhook.deliver", endpoint.Name, err, meta)
	}
}

func (d *Dispatcher) deliverWithRetry(endpoint endpoint, identity domain.Identity) error {
	var lastErr error
	for attempt := 0; attempt <= endpoint.MaxRetries; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 250 * time.Millisecond)
		}
		lastErr = d.deliverOnce(endpoint, identity)
		if lastErr == nil {
			return nil
		}
	}
	return lastErr
}

func (d *Dispatcher) deliverOnce(endpoint endpoint, identity domain.Identity) error {
	raw, err := json.Marshal(d.buildPayload(identity))
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), endpoint.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.URL, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("User-Agent", d.userAgent)
	req.Header.Set("X-PIN-Webhook-Event", "identity.changed")
	req.Header.Set("X-PIN-Webhook-Subject", identity.SubjectID)
	if endpoint.Token != "" {
		req.Header.Set("Authorization", "Bearer "+endpoint.Token)
	}
	if endpoint.Secret != "" {
		req.Header.Set("X-PIN-Webhook-Signature", "sha256="+signSHA256(raw, endpoint.Secret))
	}

	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode <= 299 {
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	msg := strings.TrimSpace(string(body))
	if msg == "" {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return fmt.Errorf("unexpected status %d: %s", resp.StatusCode, msg)
}

func (d *Dispatcher) buildPayload(identity domain.Identity) payload {
	updatedAt := identity.UpdatedAt.UTC()
	if identity.UpdatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}
	return payload{
		Event: "identity.changed",
		Meta: payloadMeta{
			BaseURL: d.baseURL,
			SentAt:  time.Now().UTC().Format(time.RFC3339),
		},
		Change: payloadChange{
			Subject:   identity.SubjectID,
			Handle:    identity.Handle,
			UpdatedAt: updatedAt.Format(time.RFC3339),
			Self:      claimsSelfURL(d.baseURL, identity.SubjectID),
		},
	}
}

func claimsSelfURL(baseURL, subjectID string) string {
	if strings.TrimSpace(subjectID) == "" {
		return ""
	}
	path := "/api/claims/" + url.PathEscape(subjectID) + "?view=public"
	if strings.TrimSpace(baseURL) == "" {
		return path
	}
	return strings.TrimRight(baseURL, "/") + path
}

func signSHA256(payload []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

func parseEndpoints(raw string, defaultTimeout time.Duration) ([]endpoint, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}

	var parsed []endpointJSON
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, err
	}
	if len(parsed) == 0 {
		return nil, nil
	}

	out := make([]endpoint, 0, len(parsed))
	seen := map[string]struct{}{}
	for _, item := range parsed {
		name := strings.TrimSpace(item.Name)
		endpointURL := strings.TrimSpace(item.URL)
		if name == "" {
			return nil, errors.New("claims webhook name is required")
		}
		if endpointURL == "" {
			return nil, fmt.Errorf("claims webhook %q url is required", name)
		}
		if _, exists := seen[strings.ToLower(name)]; exists {
			return nil, fmt.Errorf("duplicate claims webhook name %q", name)
		}
		parsedURL, err := url.Parse(endpointURL)
		if err != nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
			return nil, fmt.Errorf("claims webhook %q has invalid url", name)
		}
		if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
			return nil, fmt.Errorf("claims webhook %q requires http or https url", name)
		}
		timeout := defaultTimeout
		if item.TimeoutMS > 0 {
			timeout = time.Duration(item.TimeoutMS) * time.Millisecond
		}
		if timeout <= 0 {
			timeout = defaultTimeout
		}
		maxRetries := item.MaxRetries
		if maxRetries == 0 {
			maxRetries = defaultMaxRetries
		}
		if maxRetries < 0 {
			maxRetries = 0
		}
		if maxRetries > maxRetriesLimit {
			maxRetries = maxRetriesLimit
		}
		out = append(out, endpoint{
			Name:       name,
			URL:        parsedURL.String(),
			Token:      strings.TrimSpace(item.Token),
			Secret:     strings.TrimSpace(item.Secret),
			Timeout:    timeout,
			MaxRetries: maxRetries,
		})
		seen[strings.ToLower(name)] = struct{}{}
	}
	return out, nil
}

func (d *Dispatcher) auditDeliveryAttempt(ctx context.Context, action, target string, meta map[string]string) {
	if d.auditAttempt == nil {
		return
	}
	d.auditAttempt(ctx, action, target, cloneMeta(meta))
}

func (d *Dispatcher) auditDeliveryOutcome(ctx context.Context, action, target string, err error, meta map[string]string) {
	if d.auditOutcome == nil {
		return
	}
	d.auditOutcome(ctx, action, target, err, cloneMeta(meta))
}

func cloneMeta(meta map[string]string) map[string]string {
	if len(meta) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(meta))
	for key, value := range meta {
		out[key] = value
	}
	return out
}
