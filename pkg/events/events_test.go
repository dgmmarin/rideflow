package events_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	natsserver "github.com/nats-io/nats-server/v2/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"rideflow.io/pkg/events"
)

// startJSServerURL starts an in-process NATS server with JetStream and returns
// the client URL. Tests create their own connections so multiple can share the
// same server.
func startJSServerURL(t *testing.T) string {
	t.Helper()
	opts := &natsserver.Options{
		Port:      -1,
		JetStream: true,
		StoreDir:  t.TempDir(),
		NoLog:     true,
		NoSigs:    true,
	}
	srv, err := natsserver.NewServer(opts)
	require.NoError(t, err)
	go srv.Start()
	require.True(t, srv.ReadyForConnections(5*time.Second), "nats server did not start in time")
	t.Cleanup(srv.Shutdown)
	return srv.ClientURL()
}

// newConn creates a NATS connection to url. Callers are responsible for closing.
func newConn(t *testing.T, url string) (*nats.Conn, nats.JetStreamContext) {
	t.Helper()
	nc, err := nats.Connect(url)
	require.NoError(t, err)
	js, err := nc.JetStream()
	require.NoError(t, err)
	return nc, js
}

func TestEnsureStream_CreatesStream(t *testing.T) {
	url := startJSServerURL(t)
	_, js := newConn(t, url)
	t.Cleanup(func() {})

	err := events.EnsureStream(js, "TEST", []string{"test.>"})
	require.NoError(t, err)

	info, err := js.StreamInfo("TEST")
	require.NoError(t, err)
	assert.Equal(t, "TEST", info.Config.Name)
	assert.Equal(t, []string{"test.>"}, info.Config.Subjects)
}

func TestEnsureStream_Idempotent(t *testing.T) {
	url := startJSServerURL(t)
	_, js := newConn(t, url)

	require.NoError(t, events.EnsureStream(js, "TEST", []string{"test.>"}))
	require.NoError(t, events.EnsureStream(js, "TEST", []string{"test.>"}))
}

func TestPublisher_Publish(t *testing.T) {
	url := startJSServerURL(t)
	_, js := newConn(t, url)
	require.NoError(t, events.EnsureStream(js, "TEST", []string{"test.>"}))

	pub := events.NewPublisher(js)
	err := pub.Publish(context.Background(), "test.foo", []byte(`{"x":1}`))
	require.NoError(t, err)

	info, err := js.StreamInfo("TEST")
	require.NoError(t, err)
	assert.Equal(t, uint64(1), info.State.Msgs, "message should be durably stored in the stream")
}

func TestSubscribe_HandlerReceivesMessage(t *testing.T) {
	url := startJSServerURL(t)
	_, js := newConn(t, url)
	require.NoError(t, events.EnsureStream(js, "TEST", []string{"test.>"}))

	var received atomic.Bool
	sub, err := events.Subscribe(js, "test.foo", "consumer-recv", func(_ context.Context, _ string, data []byte) error {
		assert.Equal(t, []byte("hello"), data)
		received.Store(true)
		return nil
	})
	require.NoError(t, err)
	defer func() { _ = sub.Unsubscribe() }()

	pub := events.NewPublisher(js)
	require.NoError(t, pub.Publish(context.Background(), "test.foo", []byte("hello")))

	assert.Eventually(t, received.Load, 3*time.Second, 50*time.Millisecond)
}

func TestSubscribe_ACKsOnSuccess_NotRedelivered(t *testing.T) {
	url := startJSServerURL(t)
	_, js := newConn(t, url)
	require.NoError(t, events.EnsureStream(js, "TEST", []string{"test.>"}))

	var calls atomic.Int32
	sub, err := events.Subscribe(js, "test.ack", "consumer-ack", func(_ context.Context, _ string, _ []byte) error {
		calls.Add(1)
		return nil
	})
	require.NoError(t, err)
	defer func() { _ = sub.Unsubscribe() }()

	pub := events.NewPublisher(js)
	require.NoError(t, pub.Publish(context.Background(), "test.ack", []byte("x")))

	// Handler should be called exactly once (ACK'd, not redelivered).
	time.Sleep(400 * time.Millisecond)
	assert.Equal(t, int32(1), calls.Load())
}

func TestSubscribe_NAKsAndRedeliversOnError(t *testing.T) {
	url := startJSServerURL(t)
	_, js := newConn(t, url)
	require.NoError(t, events.EnsureStream(js, "TEST", []string{"test.>"}))

	var calls atomic.Int32
	sub, err := events.Subscribe(js, "test.nak", "consumer-nak", func(_ context.Context, _ string, _ []byte) error {
		n := calls.Add(1)
		if n < 3 {
			return errors.New("transient error")
		}
		return nil
	})
	require.NoError(t, err)
	defer func() { _ = sub.Unsubscribe() }()

	pub := events.NewPublisher(js)
	require.NoError(t, pub.Publish(context.Background(), "test.nak", []byte("x")))

	// Should be called at least 3 times (2 NAK + 1 ACK).
	assert.Eventually(t, func() bool { return calls.Load() >= 3 }, 10*time.Second, 100*time.Millisecond)
}

// TestSubscribe_DurableResumesAfterConnectionDrop verifies the core at-least-once
// guarantee: messages published while the consumer's connection is closed are
// buffered by the NATS server and delivered when a new connection subscribes with
// the same durable name.
//
// Key: we close nc1 WITHOUT calling Unsubscribe() so the durable consumer stays
// on the server. Calling Unsubscribe() would delete it.
func TestSubscribe_DurableResumesAfterConnectionDrop(t *testing.T) {
	url := startJSServerURL(t)

	// Phase 1: first "service instance" — create consumer, receive and ACK one message.
	nc1, js1 := newConn(t, url)
	require.NoError(t, events.EnsureStream(js1, "RESUME", []string{"resume.>"}))

	pub1 := events.NewPublisher(js1)
	var phase1Done atomic.Bool
	_, err := events.Subscribe(js1, "resume.ev", "svc-resume", func(_ context.Context, _ string, _ []byte) error {
		phase1Done.Store(true)
		return nil
	})
	require.NoError(t, err)

	require.NoError(t, pub1.Publish(context.Background(), "resume.ev", []byte("first")))
	assert.Eventually(t, phase1Done.Load, 3*time.Second, 50*time.Millisecond)

	// Simulate service crash: close connection without Unsubscribe.
	// The server keeps the durable consumer and will buffer subsequent messages.
	nc1.Close()

	// Phase 2: a second connection publishes while the consumer is "down".
	nc2, js2 := newConn(t, url)
	defer nc2.Close()
	pub2 := events.NewPublisher(js2)
	require.NoError(t, pub2.Publish(context.Background(), "resume.ev", []byte("second")))

	// Phase 3: new "service instance" reconnects with the same durable name.
	// It should receive the buffered "second" message.
	var phase2Done atomic.Bool
	sub2, err := events.Subscribe(js2, "resume.ev", "svc-resume", func(_ context.Context, _ string, data []byte) error {
		if string(data) == "second" {
			phase2Done.Store(true)
		}
		return nil
	})
	require.NoError(t, err)
	defer func() { _ = sub2.Unsubscribe() }()

	assert.Eventually(t, phase2Done.Load, 5*time.Second, 100*time.Millisecond,
		"durable consumer should redeliver messages buffered during connection drop")
}
