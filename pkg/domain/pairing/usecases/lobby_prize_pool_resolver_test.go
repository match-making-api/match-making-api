package usecases_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pairing_out "github.com/leet-gaming/match-making-api/pkg/domain/pairing/ports/out"
	"github.com/leet-gaming/match-making-api/pkg/domain/pairing/usecases"
)

type stubLobbyPrizePoolReader struct {
	info *pairing_out.LobbyPrizePoolInfo
	err  error
}

func (s *stubLobbyPrizePoolReader) GetByLobbyID(_ context.Context, _ uuid.UUID) (*pairing_out.LobbyPrizePoolInfo, error) {
	return s.info, s.err
}

func TestLobbyPrizePoolResolver_WinnerTakesAll(t *testing.T) {
	lobbyID := uuid.New()
	reader := &stubLobbyPrizePoolReader{
		info: &pairing_out.LobbyPrizePoolInfo{
			LobbyID:          lobbyID.String(),
			PrizePoolID:      "pool-1",
			AmountCents:      10000,
			Currency:         "BRL",
			DistributionRule: "winner_takes_all",
			Status:           "locked",
			TenantID:         "tenant-1",
			ClientID:         "client-1",
		},
	}
	resolver := usecases.NewLobbyPrizePoolResolver(reader)

	prizes, err := resolver.Resolve(context.Background(), pairing_out.PrizeResolveRequest{
		MatchID:         "match-1",
		WinnerPlayerIDs: []string{"winner-1"},
		LobbyID:         lobbyID.String(),
		PrizePoolID:     "pool-1",
		TenantID:        "tenant-1",
		ClientID:        "client-1",
	})

	require.NoError(t, err)
	require.Len(t, prizes, 1)
	assert.Equal(t, "winner-1", prizes[0].PlayerID)
	assert.Equal(t, int64(10000), prizes[0].AmountCents)
	assert.Equal(t, "BRL", prizes[0].Currency)
}

func TestLobbyPrizePoolResolver_EqualSplitAmongWinners(t *testing.T) {
	lobbyID := uuid.New()
	reader := &stubLobbyPrizePoolReader{
		info: &pairing_out.LobbyPrizePoolInfo{
			LobbyID:          lobbyID.String(),
			AmountCents:      10001,
			DistributionRule: "equal_split",
			Status:           "locked",
			TenantID:         "t",
			ClientID:         "c",
		},
	}
	resolver := usecases.NewLobbyPrizePoolResolver(reader)

	prizes, err := resolver.Resolve(context.Background(), pairing_out.PrizeResolveRequest{
		MatchID:         "m",
		WinnerPlayerIDs: []string{"a", "b"},
		LobbyID:         lobbyID.String(),
		TenantID:        "t",
		ClientID:        "c",
	})

	require.NoError(t, err)
	require.Len(t, prizes, 2)
	assert.Equal(t, int64(5001), prizes[0].AmountCents)
	assert.Equal(t, int64(5000), prizes[1].AmountCents)
	assert.Equal(t, "USD", prizes[0].Currency)
}

func TestLobbyPrizePoolResolver_SkipsWhenNotLocked(t *testing.T) {
	lobbyID := uuid.New()
	reader := &stubLobbyPrizePoolReader{
		info: &pairing_out.LobbyPrizePoolInfo{
			LobbyID:          lobbyID.String(),
			AmountCents:      5000,
			DistributionRule: "winner_take_all",
			Status:           "open",
			TenantID:         "t",
			ClientID:         "c",
		},
	}
	resolver := usecases.NewLobbyPrizePoolResolver(reader)

	prizes, err := resolver.Resolve(context.Background(), pairing_out.PrizeResolveRequest{
		MatchID:         "m",
		WinnerPlayerIDs: []string{"w"},
		LobbyID:         lobbyID.String(),
		TenantID:        "t",
		ClientID:        "c",
	})

	require.NoError(t, err)
	assert.Nil(t, prizes)
}

func TestLobbyPrizePoolResolver_SkipsMissingLobbyID(t *testing.T) {
	resolver := usecases.NewLobbyPrizePoolResolver(&stubLobbyPrizePoolReader{})

	prizes, err := resolver.Resolve(context.Background(), pairing_out.PrizeResolveRequest{
		MatchID:         "m",
		WinnerPlayerIDs: []string{"w"},
		TenantID:        "t",
		ClientID:        "c",
	})

	require.NoError(t, err)
	assert.Nil(t, prizes)
}

func TestLobbyPrizePoolResolver_SkipsOwnershipMismatch(t *testing.T) {
	lobbyID := uuid.New()
	reader := &stubLobbyPrizePoolReader{
		info: &pairing_out.LobbyPrizePoolInfo{
			LobbyID:          lobbyID.String(),
			AmountCents:      5000,
			DistributionRule: "winner_take_all",
			Status:           "locked",
			TenantID:         "other-tenant",
			ClientID:         "c",
		},
	}
	resolver := usecases.NewLobbyPrizePoolResolver(reader)

	prizes, err := resolver.Resolve(context.Background(), pairing_out.PrizeResolveRequest{
		MatchID:         "m",
		WinnerPlayerIDs: []string{"w"},
		LobbyID:         lobbyID.String(),
		TenantID:        "t",
		ClientID:        "c",
	})

	require.NoError(t, err)
	assert.Nil(t, prizes)
}

func TestLobbyPrizePoolResolver_UnsupportedRule(t *testing.T) {
	lobbyID := uuid.New()
	reader := &stubLobbyPrizePoolReader{
		info: &pairing_out.LobbyPrizePoolInfo{
			LobbyID:          lobbyID.String(),
			AmountCents:      5000,
			DistributionRule: "top_three_split",
			Status:           "locked",
			TenantID:         "t",
			ClientID:         "c",
		},
	}
	resolver := usecases.NewLobbyPrizePoolResolver(reader)

	prizes, err := resolver.Resolve(context.Background(), pairing_out.PrizeResolveRequest{
		MatchID:         "m",
		WinnerPlayerIDs: []string{"w"},
		LobbyID:         lobbyID.String(),
		TenantID:        "t",
		ClientID:        "c",
	})

	require.NoError(t, err)
	assert.Nil(t, prizes)
}

func TestLobbyPrizePoolResolver_ReaderError(t *testing.T) {
	lobbyID := uuid.New()
	reader := &stubLobbyPrizePoolReader{err: errors.New("mongo down")}
	resolver := usecases.NewLobbyPrizePoolResolver(reader)

	prizes, err := resolver.Resolve(context.Background(), pairing_out.PrizeResolveRequest{
		MatchID:         "m",
		WinnerPlayerIDs: []string{"w"},
		LobbyID:         lobbyID.String(),
		TenantID:        "t",
		ClientID:        "c",
	})

	require.Error(t, err)
	assert.Nil(t, prizes)
}

var _ pairing_out.PrizeAmountResolver = (*usecases.LobbyPrizePoolResolver)(nil)
