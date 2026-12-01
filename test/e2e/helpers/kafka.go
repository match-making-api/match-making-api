//go:build e2e
// +build e2e

package helpers

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	kafkago "github.com/segmentio/kafka-go"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/leet-gaming/match-making-api/pkg/infra/events/schemas"
	apikafka "github.com/leet-gaming/match-making-api/pkg/infra/kafka"
)

// NewKafkaPair creates a PLAINTEXT client and EventPublisher against the E2E bootstrap.
func NewKafkaPair(t *testing.T) (*apikafka.Client, *apikafka.EventPublisher) {
	t.Helper()
	cfg := &apikafka.Config{
		BootstrapServers: KafkaBootstrap(),
		SecurityProtocol: "PLAINTEXT",
		Region:           "e2e",
	}
	client, err := apikafka.NewClient(cfg)
	if err != nil {
		t.Skipf("kafka unavailable at %s: %v", KafkaBootstrap(), err)
	}
	t.Cleanup(func() { _ = client.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	conn, err := client.Dialer().DialContext(ctx, "tcp", client.Brokers()[0])
	if err != nil {
		t.Skipf("kafka dial failed at %s: %v", KafkaBootstrap(), err)
	}
	_ = conn.Close()

	return client, apikafka.NewEventPublisher(client)
}

// EnsureTopics creates topics if missing (idempotent).
func EnsureTopics(t *testing.T, client *apikafka.Client, topics ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, err := client.Dialer().DialContext(ctx, "tcp", client.Brokers()[0])
	require.NoError(t, err)
	defer conn.Close()

	controller, err := conn.Controller()
	require.NoError(t, err)
	ctrlConn, err := client.Dialer().DialContext(ctx, "tcp", fmt.Sprintf("%s:%d", controller.Host, controller.Port))
	require.NoError(t, err)
	defer ctrlConn.Close()

	configs := make([]kafkago.TopicConfig, 0, len(topics))
	for _, topic := range topics {
		configs = append(configs, kafkago.TopicConfig{
			Topic:             topic,
			NumPartitions:     1,
			ReplicationFactor: 1,
		})
	}
	_ = ctrlConn.CreateTopics(configs...)
}

// WaitForProtoEvent scans from the earliest offset for envelope type + optional subject.
func WaitForProtoEvent(t *testing.T, bootstrap, topic, eventType, subject string, timeout time.Duration) *schemas.MatchmakingEvent {
	t.Helper()
	reader := kafkago.NewReader(kafkago.ReaderConfig{
		Brokers:     []string{bootstrap},
		Topic:       topic,
		Partition:   0,
		MinBytes:    1,
		MaxBytes:    10e6,
		StartOffset: kafkago.FirstOffset,
		MaxWait:     500 * time.Millisecond,
	})
	defer reader.Close()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		msgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		msg, err := reader.ReadMessage(msgCtx)
		cancel()
		if err != nil {
			continue
		}
		var event schemas.MatchmakingEvent
		if err := protojson.Unmarshal(msg.Value, &event); err != nil {
			continue
		}
		env := event.GetEnvelope()
		if env == nil || env.GetType() != eventType {
			continue
		}
		if subject != "" && env.GetSubject() != subject {
			continue
		}
		return &event
	}
	t.Fatalf("timeout waiting for %s (subject=%s) on %s", eventType, subject, topic)
	return nil
}

// WaitForJSONEventType scans for a JSON message with event_type and optional lobby_id.
func WaitForJSONEventType(t *testing.T, bootstrap, topic, eventType, lobbyID string, timeout time.Duration) map[string]interface{} {
	t.Helper()
	reader := kafkago.NewReader(kafkago.ReaderConfig{
		Brokers:     []string{bootstrap},
		Topic:       topic,
		Partition:   0,
		MinBytes:    1,
		MaxBytes:    10e6,
		StartOffset: kafkago.FirstOffset,
		MaxWait:     500 * time.Millisecond,
	})
	defer reader.Close()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		msgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		msg, err := reader.ReadMessage(msgCtx)
		cancel()
		if err != nil {
			continue
		}
		var payload map[string]interface{}
		if err := json.Unmarshal(msg.Value, &payload); err != nil {
			continue
		}
		if et, _ := payload["event_type"].(string); et != eventType {
			continue
		}
		if lobbyID != "" {
			if id, _ := payload["lobby_id"].(string); id != lobbyID {
				continue
			}
		}
		return payload
	}
	t.Fatalf("timeout waiting for JSON event_type=%s lobby_id=%s on %s", eventType, lobbyID, topic)
	return nil
}

// PublishBytes publishes raw bytes to a topic via the client.
func PublishBytes(t *testing.T, client *apikafka.Client, topic, key string, value []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, client.PublishBytes(ctx, topic, key, value, map[string]string{
		"content-type": "application/json",
	}))
}
