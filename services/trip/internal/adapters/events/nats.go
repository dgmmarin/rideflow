// Package events implements ports.EventPublisher using NATS JetStream.
package events

import (
	"context"
	"fmt"

	"github.com/nats-io/nats.go"
)

// Publisher publishes domain events via JetStream (at-least-once, server-ack'd).
type Publisher struct{ js nats.JetStreamContext }

func NewPublisher(js nats.JetStreamContext) *Publisher { return &Publisher{js: js} }

func (p *Publisher) Publish(ctx context.Context, subject string, payload []byte) error {
	_, err := p.js.Publish(subject, payload, nats.Context(ctx))
	if err != nil {
		return fmt.Errorf("js publish %s: %w", subject, err)
	}
	return nil
}
