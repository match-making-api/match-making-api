//go:build e2e
// +build e2e

package e2e_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/leet-gaming/match-making-api/pkg/domain/pairing/usecases"
	"github.com/leet-gaming/match-making-api/pkg/infra/events/schemas"
	apikafka "github.com/leet-gaming/match-making-api/pkg/infra/kafka"
	"github.com/leet-gaming/match-making-api/test/e2e/helpers"
)

// TestMatchmakingFlow_QueueMatchCompletionRatingsPrizes covers:
// queue join (PlayerQueued) → match created → completion → ratings → prizes,
// verifying Kafka events on the canonical topics.
func TestMatchmakingFlow_QueueMatchCompletionRatingsPrizes(t *testing.T) {
	helpers.RequireInfra(t)

	client, pub := helpers.NewKafkaPair(t)
	mongo := helpers.NewMongoBundle(t)
	mongo.DropE2ECollections(t)

	topics := []string{
		apikafka.TopicMatchmakingCommands,
		apikafka.TopicMatchesCreated,
		apikafka.TopicMatchCompleted,
		apikafka.TopicMatchesResults,
		apikafka.TopicRatingsUpdated,
		apikafka.TopicPrizeDistributed,
	}
	helpers.EnsureTopics(t, client, topics...)

	tenant := helpers.NewTestTenant()
	player1 := uuid.New().String()
	player2 := uuid.New().String()
	matchID := uuid.New()
	gameID := uuid.New().String()
	bootstrap := helpers.KafkaBootstrap()
	ctx := context.Background()

	// 1) Queue join — PlayerQueued on matchmaking.commands
	queued := &schemas.MatchmakingEvent{
		Envelope: &schemas.EventEnvelope{
			Id:                uuid.New().String(),
			Type:              schemas.EventTypePlayerQueued,
			Source:            "e2e",
			Specversion:       schemas.CloudEventsSpecVersion,
			Time:              timestamppb.Now(),
			Subject:           player1,
			ResourceOwnerId:   tenant.ResourceOwnerID.String(),
			DataschemaVersion: schemas.SchemaVersionV1,
		},
		Data: &schemas.MatchmakingEvent_PlayerQueued{
			PlayerQueued: &schemas.PlayerQueuedPayload{
				PlayerId: player1,
				GameId:   gameID,
				Region:   "us-east",
				TenantId: tenant.TenantID.String(),
				ClientId: tenant.ClientID.String(),
			},
		},
	}
	queuedBytes, err := protojson.Marshal(queued)
	require.NoError(t, err)
	helpers.PublishBytes(t, client, apikafka.TopicMatchmakingCommands, player1, queuedBytes)
	gotQueued := helpers.WaitForProtoEvent(t, bootstrap, apikafka.TopicMatchmakingCommands, schemas.EventTypePlayerQueued, player1, 20*time.Second)
	require.Equal(t, player1, gotQueued.GetPlayerQueued().GetPlayerId())

	// 2) Match formation — MatchCreated on matchmaking.matches.created
	matchCreated := &schemas.MatchmakingEvent{
		Envelope: &schemas.EventEnvelope{
			Id:                uuid.New().String(),
			Type:              schemas.EventTypeMatchCreated,
			Source:            "match-making-api",
			Specversion:       schemas.CloudEventsSpecVersion,
			Time:              timestamppb.Now(),
			Subject:           matchID.String(),
			ResourceOwnerId:   tenant.ResourceOwnerID.String(),
			DataschemaVersion: schemas.SchemaVersionV1,
		},
		Data: &schemas.MatchmakingEvent_MatchCreated{
			MatchCreated: &schemas.MatchCreatedPayload{
				MatchId:  matchID.String(),
				GameId:   gameID,
				TenantId: tenant.TenantID.String(),
				ClientId: tenant.ClientID.String(),
			},
		},
	}
	require.NoError(t, pub.PublishMatchCreatedProto(ctx, matchCreated))
	gotCreated := helpers.WaitForProtoEvent(t, bootstrap, apikafka.TopicMatchesCreated, schemas.EventTypeMatchCreated, matchID.String(), 20*time.Second)
	require.Equal(t, matchID.String(), gotCreated.GetMatchCreated().GetMatchId())

	// 3) Completion → ratings → prizes via domain handlers + real Kafka/Mongo
	completedHandler := usecases.NewMatchCompletedHandler(mongo.MatchResults, pub)
	ratingsHandler := usecases.NewRatingsUpdatedHandler(mongo.PlayerRatings, mongo.RatingsProcessed, pub, nil)
	prizeHandler := usecases.NewPrizeDistributionHandler(
		helpers.FixedPrizeResolver{AmountCents: 5000, Currency: "USD"},
		mongo.PrizesDistributed,
		pub,
	)

	completedEnvelope := &schemas.EventEnvelope{
		Id:              uuid.New().String(),
		Type:            schemas.EventTypeMatchCompleted,
		Source:          "game-server",
		ResourceOwnerId: tenant.ResourceOwnerID.String(),
		CorrelationId:   uuid.New().String(),
	}
	completedPayload := &schemas.MatchCompletedPayload{
		MatchId:            matchID.String(),
		PlayerIds:          []string{player1, player2},
		WinnerTeamId:       player1,
		IsDraw:             false,
		CompletedAtEpochMs: time.Now().UnixMilli(),
		TenantId:           tenant.TenantID.String(),
		ClientId:           tenant.ClientID.String(),
	}
	require.NoError(t, completedHandler.Handle(ctx, completedEnvelope, completedPayload))

	resultsEvent := helpers.WaitForProtoEvent(t, bootstrap, apikafka.TopicMatchesResults, schemas.EventTypeMatchResultsCalculated, matchID.String(), 20*time.Second)
	resultsPayload := resultsEvent.GetMatchResultsCalculated()
	require.NotNil(t, resultsPayload)
	require.Equal(t, player1, resultsPayload.GetWinnerTeamId())

	require.NoError(t, ratingsHandler.Handle(ctx, resultsEvent.GetEnvelope(), resultsPayload))
	ratingsEvent := helpers.WaitForProtoEvent(t, bootstrap, apikafka.TopicRatingsUpdated, schemas.EventTypeRatingsUpdated, matchID.String(), 20*time.Second)
	require.NotEmpty(t, ratingsEvent.GetRatingsUpdated().GetDeltas())

	require.NoError(t, prizeHandler.Handle(ctx, resultsEvent.GetEnvelope(), resultsPayload))
	prizeEvent := helpers.WaitForProtoEvent(t, bootstrap, apikafka.TopicPrizeDistributed, schemas.EventTypePrizeDistributed, matchID.String(), 20*time.Second)
	require.NotEmpty(t, prizeEvent.GetPrizeDistributed().GetWinnerDetails())
	require.Equal(t, int64(5000), prizeEvent.GetPrizeDistributed().GetWinnerDetails()[0].GetAmountCents())
}
