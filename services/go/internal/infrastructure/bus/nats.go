package bus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
)

const (
	StreamName            = "SENDIT_EVENTS"
	SubjectEmailAccepted  = "sendit.email.accepted"
	SubjectEmailDelivered = "sendit.email.delivered"
	SubjectQuarantine     = "sendit.guard.quarantine"
	SubjectWebhookJob     = "sendit.webhook.deliver"
	SubjectAnalyticsEvent = "sendit.analytics.event"
)

// QuarantineEvent is published to NATS JetStream so the Python AI Adjudicator can process quarantined mail asynchronously.
type QuarantineEvent struct {
	QuarantineID     string   `json:"quarantine_id"`
	MessageID        string   `json:"message_id"`
	WorkspaceID      string   `json:"workspace_id"`
	TrustTier        string   `json:"trust_tier"`
	From             string   `json:"from"`
	To               []string `json:"to"`
	Subject          string   `json:"subject"`
	TextBody         string   `json:"text_body"`
	HTMLBody         string   `json:"html_body,omitempty"`
	SpamScore        float64  `json:"spam_score"`
	AIPhishScore     float64  `json:"ai_phish_score"`
	ThreatCategory   string   `json:"ai_threat_category"`
	TriggeredSymbols []string `json:"triggered_symbols,omitempty"`
	CreatedAt        string   `json:"created_at"`
}

// EventBus wraps NATS JetStream for durable async event publishing and subscriptions.
type EventBus struct {
	conn   *nats.Conn
	js     nats.JetStreamContext
	logger *slog.Logger
}

// ConnectNATS connects to NATS and auto-provisions the SENDIT_EVENTS JetStream stream.
func ConnectNATS(natsURL string, logger *slog.Logger) (*EventBus, error) {
	u := strings.TrimSpace(natsURL)
	if u == "" {
		return nil, errors.New("NATS_URL is empty")
	}
	nc, err := nats.Connect(u,
		nats.Name("sendit-go"),
		nats.Timeout(3*time.Second),
		nats.ReconnectWait(2*time.Second),
		nats.MaxReconnects(-1),
	)
	if err != nil {
		return nil, fmt.Errorf("connect nats: %w", err)
	}
	js, err := nc.JetStream()
	if err != nil {
		nc.Close()
		return nil, fmt.Errorf("init jetstream: %w", err)
	}

	// Ensure SENDIT_EVENTS stream exists (idempotent).
	if _, err := js.StreamInfo(StreamName); err != nil {
		_, err = js.AddStream(&nats.StreamConfig{
			Name:      StreamName,
			Subjects:  []string{"sendit.>"},
			Retention: nats.LimitsPolicy,
			MaxAge:    7 * 24 * time.Hour,
			Storage:   nats.FileStorage,
		})
		if err != nil && logger != nil {
			logger.Warn("nats jetstream stream provisioning warning", "stream", StreamName, "error", err)
		}
	}

	return &EventBus{conn: nc, js: js, logger: logger}, nil
}

func (b *EventBus) Enabled() bool {
	return b != nil && b.js != nil && b.conn != nil && !b.conn.IsClosed()
}

func (b *EventBus) Close() error {
	if b == nil || b.conn == nil {
		return nil
	}
	_ = b.conn.Drain()
	b.conn.Close()
	return nil
}

func (b *EventBus) PublishJSON(ctx context.Context, subject string, payload any) error {
	if !b.Enabled() {
		return nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = b.js.Publish(subject, raw, nats.Context(ctx))
	return err
}

func (b *EventBus) PublishQuarantine(ctx context.Context, ev QuarantineEvent) error {
	if ev.CreatedAt == "" {
		ev.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	return b.PublishJSON(ctx, SubjectQuarantine, ev)
}

func (b *EventBus) PublishAnalytics(ctx context.Context, ev any) error {
	return b.PublishJSON(ctx, SubjectAnalyticsEvent, ev)
}

func (b *EventBus) PublishWebhookJob(ctx context.Context, job any) error {
	return b.PublishJSON(ctx, SubjectWebhookJob, job)
}

// SubscribeDurable creates a push/async JetStream subscription cancelled when ctx completes.
func (b *EventBus) SubscribeDurable(ctx context.Context, subject, durableName string, handler func(data []byte) error) error {
	if !b.Enabled() {
		return nil
	}
	sub, err := b.js.Subscribe(subject, func(msg *nats.Msg) {
		if err := handler(msg.Data); err != nil {
			_ = msg.Nak()
			return
		}
		_ = msg.Ack()
	}, nats.Durable(durableName), nats.ManualAck(), nats.AckWait(30*time.Second))
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		_ = sub.Drain()
	}()
	return nil
}
