package usecases

import (
	"context"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	pairing_out "github.com/leet-gaming/match-making-api/pkg/domain/pairing/ports/out"
)

const (
	distributionWinnerTakeAll  = "winner_take_all"
	distributionWinnerTakesAll = "winner_takes_all"
	distributionEqualSplit     = "equal_split"

	prizePoolStatusLocked = "locked"
)

// LobbyPrizePoolResolver resolves prize amounts from a lobby prize pool.
// Match-making only calculates amounts for PrizeDistributed; it does not transfer funds.
type LobbyPrizePoolResolver struct {
	reader pairing_out.LobbyPrizePoolReader
}

// NewLobbyPrizePoolResolver creates a resolver backed by lobby prize-pool data.
func NewLobbyPrizePoolResolver(reader pairing_out.LobbyPrizePoolReader) pairing_out.PrizeAmountResolver {
	return &LobbyPrizePoolResolver{reader: reader}
}

// Resolve loads the lobby prize pool and applies the distribution rule to winners.
// Returns nil/empty when there is no distributable pool (skip PrizeDistributed).
func (r *LobbyPrizePoolResolver) Resolve(ctx context.Context, req pairing_out.PrizeResolveRequest) ([]pairing_out.WinnerPrize, error) {
	if len(req.WinnerPlayerIDs) == 0 {
		return nil, nil
	}

	lobbyID := strings.TrimSpace(req.LobbyID)
	if lobbyID == "" {
		slog.InfoContext(ctx, "Prize resolve skipped: missing lobby_id",
			"match_id", req.MatchID,
			"prize_pool_id", req.PrizePoolID)
		return nil, nil
	}

	id, err := uuid.Parse(lobbyID)
	if err != nil {
		slog.ErrorContext(ctx, "Prize resolve skipped: invalid lobby_id",
			"match_id", req.MatchID,
			"lobby_id", lobbyID,
			"error", err)
		return nil, nil
	}

	info, err := r.reader.GetByLobbyID(ctx, id)
	if err != nil {
		return nil, err
	}
	if info == nil {
		slog.InfoContext(ctx, "Prize resolve skipped: lobby not found or has no prize pool",
			"match_id", req.MatchID,
			"lobby_id", lobbyID)
		return nil, nil
	}

	if !ownershipMatches(req, info) {
		slog.ErrorContext(ctx, "Prize resolve skipped: lobby ownership mismatch",
			"match_id", req.MatchID,
			"lobby_id", lobbyID,
			"tenant_id", req.TenantID,
			"client_id", req.ClientID)
		return nil, nil
	}

	if req.PrizePoolID != "" && info.PrizePoolID != "" && req.PrizePoolID != info.PrizePoolID {
		slog.ErrorContext(ctx, "Prize resolve skipped: prize_pool_id mismatch",
			"match_id", req.MatchID,
			"lobby_id", lobbyID,
			"request_prize_pool_id", req.PrizePoolID,
			"lobby_prize_pool_id", info.PrizePoolID)
		return nil, nil
	}

	if info.AmountCents <= 0 {
		slog.InfoContext(ctx, "Prize resolve skipped: zero prize pool amount",
			"match_id", req.MatchID,
			"lobby_id", lobbyID)
		return nil, nil
	}

	// Locked is the escrow-equivalent of "Distributing" before payout event publish.
	if !strings.EqualFold(strings.TrimSpace(info.Status), prizePoolStatusLocked) {
		slog.InfoContext(ctx, "Prize resolve skipped: prize pool not locked",
			"match_id", req.MatchID,
			"lobby_id", lobbyID,
			"status", info.Status)
		return nil, nil
	}

	currency := strings.TrimSpace(info.Currency)
	if currency == "" {
		currency = "USD"
	}

	amounts, ok := applyDistribution(info.DistributionRule, info.AmountCents, len(req.WinnerPlayerIDs))
	if !ok {
		slog.InfoContext(ctx, "Prize resolve skipped: unsupported distribution rule",
			"match_id", req.MatchID,
			"lobby_id", lobbyID,
			"distribution_rule", info.DistributionRule)
		return nil, nil
	}

	out := make([]pairing_out.WinnerPrize, len(req.WinnerPlayerIDs))
	for i, playerID := range req.WinnerPlayerIDs {
		out[i] = pairing_out.WinnerPrize{
			PlayerID:    playerID,
			AmountCents: amounts[i],
			Currency:    currency,
		}
	}

	slog.InfoContext(ctx, "Prize amounts resolved from lobby prize pool",
		"match_id", req.MatchID,
		"lobby_id", lobbyID,
		"prize_pool_id", info.PrizePoolID,
		"distribution_rule", info.DistributionRule,
		"winner_count", len(out),
		"amount_cents", info.AmountCents)

	return out, nil
}

func ownershipMatches(req pairing_out.PrizeResolveRequest, info *pairing_out.LobbyPrizePoolInfo) bool {
	tenant := strings.TrimSpace(req.TenantID)
	client := strings.TrimSpace(req.ClientID)
	if tenant == "" || client == "" {
		return false
	}
	if info.TenantID != "" && !strings.EqualFold(info.TenantID, tenant) {
		return false
	}
	if info.ClientID != "" && !strings.EqualFold(info.ClientID, client) {
		return false
	}
	return true
}

func applyDistribution(rule string, totalCents int64, winnerCount int) ([]int64, bool) {
	if winnerCount <= 0 || totalCents <= 0 {
		return nil, false
	}
	normalized := strings.ToLower(strings.TrimSpace(rule))
	switch normalized {
	case distributionWinnerTakeAll, distributionWinnerTakesAll, distributionEqualSplit, "":
		return splitAmountCents(totalCents, winnerCount), true
	default:
		return nil, false
	}
}

func splitAmountCents(total int64, n int) []int64 {
	base := total / int64(n)
	rem := total % int64(n)
	out := make([]int64, n)
	for i := range out {
		out[i] = base
		if int64(i) < rem {
			out[i]++
		}
	}
	return out
}
