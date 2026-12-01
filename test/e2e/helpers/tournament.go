//go:build e2e
// +build e2e

package helpers

import (
	"context"
	"sync"

	"github.com/google/uuid"

	lobbyusecase "github.com/leet-gaming/match-making-api/pkg/domain/lobbies/usecase"
	"github.com/leet-gaming/match-making-api/pkg/domain/lobbies/entities"
	"github.com/leet-gaming/match-making-api/pkg/infra/events/schemas"
	apikafka "github.com/leet-gaming/match-making-api/pkg/infra/kafka"
)

// LobbyStore is an in-memory store shared by create/join/start use cases.
type LobbyStore struct {
	mu   sync.Mutex
	byID map[uuid.UUID]*entities.Lobby
}

// NewLobbyStore creates an empty lobby store.
func NewLobbyStore() *LobbyStore {
	return &LobbyStore{byID: make(map[uuid.UUID]*entities.Lobby)}
}

// Create implements LobbyPersister.
func (s *LobbyStore) Create(_ context.Context, lobby *entities.Lobby) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *lobby
	s.byID[lobby.ID] = &cp
	return nil
}

// GetByID implements TournamentLobbyStore.
func (s *LobbyStore) GetByID(_ context.Context, id uuid.UUID) (*entities.Lobby, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lobby, ok := s.byID[id]
	if !ok {
		return nil, nil
	}
	cp := *lobby
	return &cp, nil
}

// Update implements TournamentLobbyStore.
func (s *LobbyStore) Update(_ context.Context, lobby *entities.Lobby) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *lobby
	s.byID[lobby.ID] = &cp
	return nil
}

// JoinAdapter maps EventPublisher to TournamentJoinPublisher.
type JoinAdapter struct {
	Pub *apikafka.EventPublisher
}

// PublishChargeableOperationRequested forwards billing chargeable events.
func (a JoinAdapter) PublishChargeableOperationRequested(ctx context.Context, event *schemas.ChargeableOperationEvent) error {
	return a.Pub.PublishChargeableOperationRequested(ctx, event)
}

// PublishPlayerJoinedTournament publishes PLAYER_JOINED_TOURNAMENT on lobby topic.
func (a JoinAdapter) PublishPlayerJoinedTournament(ctx context.Context, notice lobbyusecase.PlayerJoinedNotice) error {
	return a.Pub.PublishLobbyEvent(ctx, &apikafka.LobbyEvent{
		LobbyID:   notice.LobbyID,
		EventType: apikafka.EventTypePlayerJoinedTournament,
		PlayerIDs: []uuid.UUID{notice.PlayerID},
		GameType:  notice.GameType,
		Region:    notice.Region,
		Metadata: map[string]string{
			"status":            notice.Status,
			"tenant_id":         notice.TenantID,
			"client_id":         notice.ClientID,
			"resource_owner_id": notice.ResourceOwnerID,
		},
	})
}

// PrizeLockAdapter maps EventPublisher to PrizePoolPublisher.
type PrizeLockAdapter struct {
	Pub *apikafka.EventPublisher
}

// PublishPrizePoolLocked publishes a prize-pool locked update.
func (a PrizeLockAdapter) PublishPrizePoolLocked(ctx context.Context, notice lobbyusecase.PrizePoolLockedNotice) error {
	return a.Pub.PublishPrizePoolEvent(ctx, &apikafka.PrizePoolEvent{
		PoolID:      notice.PoolID,
		LobbyID:     notice.LobbyID,
		EventType:   apikafka.EventTypePrizePoolUpdated,
		TotalAmount: notice.TotalAmount,
		Currency:    notice.Currency,
		Metadata: map[string]string{
			"status":            entities.PrizePoolStatusLocked,
			"tenant_id":         notice.TenantID,
			"client_id":         notice.ClientID,
			"resource_owner_id": notice.ResourceOwnerID,
		},
	})
}

// NoopHandoff ignores match formation handoff (server allocation is out of this suite slice).
type NoopHandoff struct{}

// EnqueueAndBroadcast implements MatchFormationHandoff.
func (NoopHandoff) EnqueueAndBroadcast(context.Context, uuid.UUID, uuid.UUID, string, []uuid.UUID, string, string, string) error {
	return nil
}
