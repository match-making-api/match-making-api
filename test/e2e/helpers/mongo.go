//go:build e2e
// +build e2e

package helpers

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/leet-gaming/match-making-api/pkg/infra/db/mongodb"
	pairing_out "github.com/leet-gaming/match-making-api/pkg/domain/pairing/ports/out"
)

// MongoBundle holds Mongo-backed repositories used by E2E handlers.
type MongoBundle struct {
	Client           *mongo.Client
	DBName           string
	MatchResults     pairing_out.MatchResultRepository
	PlayerRatings    pairing_out.PlayerRatingRepository
	RatingsProcessed pairing_out.RatingsProcessedStore
	PrizesDistributed pairing_out.PrizesDistributedStore
}

// NewMongoBundle connects to MongoDB or skips the test.
func NewMongoBundle(t *testing.T) *MongoBundle {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(MongoURI()))
	if err != nil {
		t.Skipf("mongodb connect failed: %v", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		_ = client.Disconnect(context.Background())
		t.Skipf("mongodb ping failed at %s: %v", MongoURI(), err)
	}
	t.Cleanup(func() { _ = client.Disconnect(context.Background()) })

	dbName := MongoDBName()
	return &MongoBundle{
		Client:            client,
		DBName:            dbName,
		MatchResults:      mongodb.NewMatchResultRepository(client, dbName),
		PlayerRatings:     mongodb.NewPlayerRatingRepository(client, dbName),
		RatingsProcessed:  mongodb.NewRatingsProcessedStore(client, dbName),
		PrizesDistributed: mongodb.NewPrizesDistributedStore(client, dbName),
	}
}

// DropE2ECollections clears collections used by this suite (best-effort isolation).
func (b *MongoBundle) DropE2ECollections(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db := b.Client.Database(b.DBName)
	for _, name := range []string{"match_results", "player_ratings", "ratings_processed", "prizes_distributed", "rating_audit"} {
		_ = db.Collection(name).Drop(ctx)
	}
	require.NoError(t, ctx.Err())
}
