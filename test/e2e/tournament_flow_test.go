//go:build e2e
// +build e2e

package e2e_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	lobbyusecase "github.com/leet-gaming/match-making-api/pkg/domain/lobbies/usecase"
	"github.com/leet-gaming/match-making-api/pkg/domain/lobbies/entities"
	apikafka "github.com/leet-gaming/match-making-api/pkg/infra/kafka"
	"github.com/leet-gaming/match-making-api/test/e2e/helpers"
)

// TestTournamentFlow_LobbyJoinStartComplete covers tournament lobby → join → start
// and verifies LobbyCreated, PrizePoolCreated, PlayerJoinedTournament, and prize lock events on Kafka.
func TestTournamentFlow_LobbyJoinStartComplete(t *testing.T) {
	helpers.RequireInfra(t)

	client, pub := helpers.NewKafkaPair(t)
	helpers.EnsureTopics(t, client,
		apikafka.TopicLobbyEvents,
		apikafka.TopicPrizePoolEvents,
		apikafka.TopicChargeableRequested,
	)

	bootstrap := helpers.KafkaBootstrap()
	store := helpers.NewLobbyStore()
	tenant := helpers.NewTestTenant()
	ctx := context.Background()

	createUC := &lobbyusecase.CreateTournamentLobbyUseCase{Lobbies: store, Events: pub}
	lobby, err := createUC.Execute(ctx, lobbyusecase.CreateTournamentLobbyCommand{
		TournamentID:     uuid.New(),
		Name:             "E2E Cup",
		GameID:           "cs2",
		Region:           "br",
		MaxPlayers:       4,
		DistributionRule: "winner_takes_all",
		AmountCents:      50000,
		Owner:            tenant.Owner(),
	})
	require.NoError(t, err)
	require.Equal(t, entities.LobbyStatusOpen, lobby.Status)

	lobbyID := lobby.ID.String()
	_ = helpers.WaitForJSONEventType(t, bootstrap, apikafka.TopicLobbyEvents, apikafka.EventTypeLobbyCreated, lobbyID, 20*time.Second)
	_ = helpers.WaitForJSONEventType(t, bootstrap, apikafka.TopicPrizePoolEvents, apikafka.EventTypePrizePoolCreated, lobbyID, 20*time.Second)

	lobby.PrizePool.EntryFeeCents = 0
	require.NoError(t, store.Update(ctx, lobby))

	joinUC := lobbyusecase.NewJoinTournamentUseCase(store, helpers.JoinAdapter{Pub: pub})
	playerA := uuid.New()
	playerB := uuid.New()
	for _, pid := range []uuid.UUID{playerA, playerB} {
		_, _, err := joinUC.Execute(ctx, lobbyusecase.JoinTournamentInput{
			LobbyID:  lobby.ID,
			PlayerID: pid,
			Caller:   tenant.Owner(),
		})
		require.NoError(t, err)
	}
	_ = helpers.WaitForJSONEventType(t, bootstrap, apikafka.TopicLobbyEvents, apikafka.EventTypePlayerJoinedTournament, lobbyID, 20*time.Second)

	startUC := lobbyusecase.NewStartTournamentMatchUseCase(
		store,
		helpers.PrizeLockAdapter{Pub: pub},
		helpers.NoopHandoff{},
	)
	started, err := startUC.Execute(ctx, lobbyusecase.StartTournamentMatchInput{
		LobbyID: lobby.ID,
		MatchID: uuid.New(),
		Caller:  tenant.Owner(),
	})
	require.NoError(t, err)
	require.Equal(t, entities.LobbyStatusStarting, started.Status)
	require.Equal(t, entities.PrizePoolStatusLocked, started.PrizePool.Status)

	locked := helpers.WaitForJSONEventType(t, bootstrap, apikafka.TopicPrizePoolEvents, apikafka.EventTypePrizePoolUpdated, lobbyID, 20*time.Second)
	meta, _ := locked["metadata"].(map[string]interface{})
	require.Equal(t, entities.PrizePoolStatusLocked, meta["status"])
}
