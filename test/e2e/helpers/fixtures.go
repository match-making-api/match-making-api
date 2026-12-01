//go:build e2e
// +build e2e

package helpers

import (
	"context"

	"github.com/google/uuid"

	"github.com/leet-gaming/match-making-api/pkg/common"
	pairing_out "github.com/leet-gaming/match-making-api/pkg/domain/pairing/ports/out"
)

// TestTenant holds stable multi-tenant identifiers for an E2E run.
type TestTenant struct {
	TenantID        uuid.UUID
	ClientID        uuid.UUID
	ResourceOwnerID uuid.UUID
}

// NewTestTenant builds unique tenant/client/owner IDs.
func NewTestTenant() TestTenant {
	return TestTenant{
		TenantID:        uuid.New(),
		ClientID:        uuid.New(),
		ResourceOwnerID: uuid.New(),
	}
}

// Owner returns a ResourceOwner for lobby commands.
func (t TestTenant) Owner() common.ResourceOwner {
	return common.ResourceOwner{
		TenantID: t.TenantID,
		ClientID: t.ClientID,
		UserID:   t.ResourceOwnerID,
	}
}

// FixedPrizeResolver returns a fixed prize amount per winner (E2E only).
type FixedPrizeResolver struct {
	AmountCents int64
	Currency    string
}

// Resolve implements pairing_out.PrizeAmountResolver.
func (r FixedPrizeResolver) Resolve(_ context.Context, req pairing_out.PrizeResolveRequest) ([]pairing_out.WinnerPrize, error) {
	currency := r.Currency
	if currency == "" {
		currency = "USD"
	}
	amount := r.AmountCents
	if amount <= 0 {
		amount = 5000
	}
	out := make([]pairing_out.WinnerPrize, 0, len(req.WinnerPlayerIDs))
	for _, pid := range req.WinnerPlayerIDs {
		out = append(out, pairing_out.WinnerPrize{
			PlayerID:    pid,
			AmountCents: amount,
			Currency:    currency,
		})
	}
	return out, nil
}
