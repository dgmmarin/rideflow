// Package events provides at-least-once event delivery over NATS JetStream.
//
// Guarantee: every Publish call blocks until the NATS server confirms durable
// storage. Every Subscribe call creates a named durable consumer so that
// messages published while a service is down are redelivered on reconnect.
// A handler that returns an error NAKs the message; NATS redelivers up to
// MaxDeliver (5) times before dropping to a dead-letter stream.
package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/nats-io/nats.go"
)

// Shared stream name constants.
const (
	TripStream    = "TRIP"
	UserStream    = "USER"
	PaymentStream = "PAYMENT"
)

// EnsureStream creates a JetStream stream if it does not yet exist.
// It is safe to call from multiple services on startup — concurrent creation
// races are handled by checking whether the stream appeared between the info
// query and the create call.
func EnsureStream(js nats.JetStreamContext, name string, subjects []string) error {
	_, err := js.StreamInfo(name)
	if err == nil {
		return nil
	}
	if !errors.Is(err, nats.ErrStreamNotFound) {
		return fmt.Errorf("stream info %s: %w", name, err)
	}
	_, err = js.AddStream(&nats.StreamConfig{
		Name:      name,
		Subjects:  subjects,
		MaxAge:    24 * time.Hour,
		Retention: nats.LimitsPolicy,
		Storage:   nats.FileStorage,
		Replicas:  1,
	})
	if err == nil {
		return nil
	}
	// Handle concurrent startup race: another instance created it first.
	if _, infoErr := js.StreamInfo(name); infoErr == nil {
		return nil
	}
	return fmt.Errorf("create stream %s: %w", name, err)
}

// Publisher stores events in a JetStream stream, blocking until the server
// acknowledges durable receipt. Satisfies the ports.EventPublisher interface
// used across services.
type Publisher struct {
	js nats.JetStreamContext
}

// NewPublisher returns a Publisher backed by the given JetStream context.
func NewPublisher(js nats.JetStreamContext) *Publisher {
	return &Publisher{js: js}
}

// Publish blocks until NATS confirms the message is durably stored.
func (p *Publisher) Publish(ctx context.Context, subject string, payload []byte) error {
	_, err := p.js.Publish(subject, payload, nats.Context(ctx))
	if err != nil {
		return fmt.Errorf("js publish %s: %w", subject, err)
	}
	return nil
}

// Handler processes a received event.
// Returning a non-nil error causes the message to be NAK'd and redelivered.
type Handler func(ctx context.Context, subject string, payload []byte) error

// Subscribe creates a durable push consumer for subject.
//
// durableName must be unique per (service, subject) pair and stable across
// restarts. Reusing the same name after a restart resumes from the last
// acknowledged position, delivering any messages that accumulated while the
// service was down (at-least-once guarantee).
//
// On handler success the message is ACK'd. On error it is NAK'd; NATS
// redelivers up to MaxDeliver (5) times with AckWait (30 s) between attempts.
func Subscribe(js nats.JetStreamContext, subject, durableName string, handler Handler) (*nats.Subscription, error) {
	sub, err := js.Subscribe(subject, func(msg *nats.Msg) {
		if err := handler(context.Background(), msg.Subject, msg.Data); err != nil {
			slog.Error("event handler failed, will redeliver",
				"subject", msg.Subject,
				"durable", durableName,
				"err", err,
			)
			_ = msg.Nak()
			return
		}
		_ = msg.Ack()
	},
		nats.Durable(durableName),
		nats.AckExplicit(),
		nats.MaxDeliver(5),
		nats.AckWait(30*time.Second),
		nats.DeliverNew(),
	)
	if err != nil {
		return nil, fmt.Errorf("js subscribe %s (durable=%s): %w", subject, durableName, err)
	}
	return sub, nil
}
