package pairing_out

import (
	"context"

	"github.com/google/uuid"
)

// LobbyPrizePoolInfo is the prize-pool slice of a lobby needed for distribution.
type LobbyPrizePoolInfo struct {
	LobbyID          string
	PrizePoolID      string
	AmountCents      int64
	Currency         string
	DistributionRule string
	Status           string
	TenantID         string
	ClientID         string
}

// LobbyPrizePoolReader loads prize-pool configuration for a lobby.
type LobbyPrizePoolReader interface {
	GetByLobbyID(ctx context.Context, lobbyID uuid.UUID) (*LobbyPrizePoolInfo, error)
}
