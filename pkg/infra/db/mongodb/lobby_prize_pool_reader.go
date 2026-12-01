package mongodb

import (
	"context"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/mongo"

	pairing_out "github.com/leet-gaming/match-making-api/pkg/domain/pairing/ports/out"
)

// Ensure lobbyPrizePoolReader implements LobbyPrizePoolReader.
var _ pairing_out.LobbyPrizePoolReader = (*lobbyPrizePoolReader)(nil)

type lobbyPrizePoolReader struct {
	repo *LobbyRepository
}

// NewLobbyPrizePoolReader creates a LobbyPrizePoolReader backed by LobbyRepository.
func NewLobbyPrizePoolReader(client *mongo.Client, dbName string) pairing_out.LobbyPrizePoolReader {
	return &lobbyPrizePoolReader{repo: NewLobbyRepository(client, dbName)}
}

// GetByLobbyID returns prize-pool info for the lobby, or nil when missing / no pool.
func (r *lobbyPrizePoolReader) GetByLobbyID(ctx context.Context, lobbyID uuid.UUID) (*pairing_out.LobbyPrizePoolInfo, error) {
	lobby, err := r.repo.GetByID(ctx, lobbyID)
	if err != nil {
		return nil, err
	}
	if lobby == nil || lobby.PrizePool == nil {
		return nil, nil
	}

	pool := lobby.PrizePool
	info := &pairing_out.LobbyPrizePoolInfo{
		LobbyID:          lobby.ID.String(),
		PrizePoolID:      pool.PrizePoolID,
		AmountCents:      pool.AmountCents,
		Currency:         pool.Currency,
		DistributionRule: pool.DistributionRule,
		Status:           pool.Status,
		TenantID:         lobby.TenantID.String(),
		ClientID:         lobby.ClientID.String(),
	}
	if lobby.TenantID == uuid.Nil && lobby.ResourceOwner.TenantID != uuid.Nil {
		info.TenantID = lobby.ResourceOwner.TenantID.String()
	}
	if lobby.ClientID == uuid.Nil && lobby.ResourceOwner.ClientID != uuid.Nil {
		info.ClientID = lobby.ResourceOwner.ClientID.String()
	}
	return info, nil
}
