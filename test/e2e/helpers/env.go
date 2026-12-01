//go:build e2e
// +build e2e

package helpers

import (
	"os"
	"testing"
)

// KafkaBootstrap returns the Kafka bootstrap servers for E2E.
func KafkaBootstrap() string {
	if v := os.Getenv("KAFKA_BOOTSTRAP_SERVERS"); v != "" {
		return v
	}
	return "127.0.0.1:29092"
}

// MongoURI returns the MongoDB URI for E2E.
func MongoURI() string {
	if v := os.Getenv("MONGO_URI"); v != "" {
		return v
	}
	return "mongodb://127.0.0.1:37019/matchmaking_e2e"
}

// MongoDBName returns the database name for E2E.
func MongoDBName() string {
	if v := os.Getenv("MONGO_DB_NAME"); v != "" {
		return v
	}
	return "matchmaking_e2e"
}

// RequireInfra skips the test when Kafka or MongoDB are unreachable.
func RequireInfra(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping e2e in -short mode")
	}
	if os.Getenv("E2E_SKIP_INFRA") == "1" {
		t.Skip("E2E_SKIP_INFRA=1")
	}
}
