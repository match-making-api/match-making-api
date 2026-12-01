package contract_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/leet-gaming/match-making-api/pkg/infra/events/schemas"
)

// Contract tests ensure producer payloads marshal/unmarshal with canonical envelope + type constants.
func TestSchemaContract_KeyMatchmakingEvents(t *testing.T) {
	cases := []struct {
		name      string
		eventType string
		build     func() *schemas.MatchmakingEvent
		assert    func(t *testing.T, e *schemas.MatchmakingEvent)
	}{
		{
			name:      "PlayerQueued",
			eventType: schemas.EventTypePlayerQueued,
			build: func() *schemas.MatchmakingEvent {
				return &schemas.MatchmakingEvent{
					Envelope: baseEnvelope(schemas.EventTypePlayerQueued, "player-1"),
					Data: &schemas.MatchmakingEvent_PlayerQueued{
						PlayerQueued: &schemas.PlayerQueuedPayload{
							PlayerId: "player-1",
							GameId:   "game-1",
							Region:   "us-east",
							TenantId: uuid.New().String(),
							ClientId: uuid.New().String(),
						},
					},
				}
			},
			assert: func(t *testing.T, e *schemas.MatchmakingEvent) {
				require.NotNil(t, e.GetPlayerQueued())
				require.Equal(t, "player-1", e.GetPlayerQueued().GetPlayerId())
			},
		},
		{
			name:      "MatchCreated",
			eventType: schemas.EventTypeMatchCreated,
			build: func() *schemas.MatchmakingEvent {
				return &schemas.MatchmakingEvent{
					Envelope: baseEnvelope(schemas.EventTypeMatchCreated, "match-1"),
					Data: &schemas.MatchmakingEvent_MatchCreated{
						MatchCreated: &schemas.MatchCreatedPayload{
							MatchId:  "match-1",
							GameId:   "game-1",
							TenantId: uuid.New().String(),
							ClientId: uuid.New().String(),
						},
					},
				}
			},
			assert: func(t *testing.T, e *schemas.MatchmakingEvent) {
				require.Equal(t, "match-1", e.GetMatchCreated().GetMatchId())
			},
		},
		{
			name:      "MatchCompleted",
			eventType: schemas.EventTypeMatchCompleted,
			build: func() *schemas.MatchmakingEvent {
				return &schemas.MatchmakingEvent{
					Envelope: baseEnvelope(schemas.EventTypeMatchCompleted, "match-1"),
					Data: &schemas.MatchmakingEvent_MatchCompleted{
						MatchCompleted: &schemas.MatchCompletedPayload{
							MatchId:   "match-1",
							PlayerIds: []string{"p1", "p2"},
							TenantId:  uuid.New().String(),
							ClientId:  uuid.New().String(),
						},
					},
				}
			},
			assert: func(t *testing.T, e *schemas.MatchmakingEvent) {
				require.Len(t, e.GetMatchCompleted().GetPlayerIds(), 2)
			},
		},
		{
			name:      "MatchResultsCalculated",
			eventType: schemas.EventTypeMatchResultsCalculated,
			build: func() *schemas.MatchmakingEvent {
				return &schemas.MatchmakingEvent{
					Envelope: baseEnvelope(schemas.EventTypeMatchResultsCalculated, "match-1"),
					Data: &schemas.MatchmakingEvent_MatchResultsCalculated{
						MatchResultsCalculated: &schemas.MatchResultsCalculatedPayload{
							MatchId:         "match-1",
							PlayerIds:       []string{"p1", "p2"},
							WinnerTeamId:    "p1",
							TenantId:        uuid.New().String(),
							ClientId:        uuid.New().String(),
							ResourceOwnerId: uuid.New().String(),
						},
					},
				}
			},
			assert: func(t *testing.T, e *schemas.MatchmakingEvent) {
				require.Equal(t, "p1", e.GetMatchResultsCalculated().GetWinnerTeamId())
			},
		},
		{
			name:      "RatingsUpdated",
			eventType: schemas.EventTypeRatingsUpdated,
			build: func() *schemas.MatchmakingEvent {
				return &schemas.MatchmakingEvent{
					Envelope: baseEnvelope(schemas.EventTypeRatingsUpdated, "match-1"),
					Data: &schemas.MatchmakingEvent_RatingsUpdated{
						RatingsUpdated: &schemas.RatingsUpdatedPayload{
							MatchId: "match-1",
							Deltas: []*schemas.PlayerRatingDelta{
								{PlayerId: "p1", MmrBefore: 1500, MmrAfter: 1516, Delta: 16},
							},
							TenantId:        uuid.New().String(),
							ClientId:        uuid.New().String(),
							ResourceOwnerId: uuid.New().String(),
						},
					},
				}
			},
			assert: func(t *testing.T, e *schemas.MatchmakingEvent) {
				require.Equal(t, int32(16), e.GetRatingsUpdated().GetDeltas()[0].GetDelta())
			},
		},
		{
			name:      "PrizeDistributed",
			eventType: schemas.EventTypePrizeDistributed,
			build: func() *schemas.MatchmakingEvent {
				return &schemas.MatchmakingEvent{
					Envelope: baseEnvelope(schemas.EventTypePrizeDistributed, "match-1"),
					Data: &schemas.MatchmakingEvent_PrizeDistributed{
						PrizeDistributed: &schemas.PrizeDistributedPayload{
							MatchId: "match-1",
							WinnerDetails: []*schemas.WinnerPrizeDetail{
								{PlayerId: "p1", AmountCents: 5000, Currency: "USD"},
							},
							TenantId:        uuid.New().String(),
							ClientId:        uuid.New().String(),
							ResourceOwnerId: uuid.New().String(),
							Currency:        "USD",
						},
					},
				}
			},
			assert: func(t *testing.T, e *schemas.MatchmakingEvent) {
				require.Equal(t, int64(5000), e.GetPrizeDistributed().GetWinnerDetails()[0].GetAmountCents())
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			original := tc.build()
			require.Equal(t, tc.eventType, original.GetEnvelope().GetType())
			require.Equal(t, schemas.CloudEventsSpecVersion, original.GetEnvelope().GetSpecversion())
			require.Equal(t, int32(schemas.SchemaVersionV1), original.GetEnvelope().GetDataschemaVersion())

			raw, err := protojson.Marshal(original)
			require.NoError(t, err)

			var roundTrip schemas.MatchmakingEvent
			require.NoError(t, protojson.Unmarshal(raw, &roundTrip))
			require.Equal(t, tc.eventType, roundTrip.GetEnvelope().GetType())
			tc.assert(t, &roundTrip)
		})
	}
}

func baseEnvelope(eventType, subject string) *schemas.EventEnvelope {
	return &schemas.EventEnvelope{
		Id:                uuid.New().String(),
		Type:              eventType,
		Source:            "contract-test",
		Specversion:       schemas.CloudEventsSpecVersion,
		Time:              timestamppb.Now(),
		Subject:           subject,
		ResourceOwnerId:   uuid.New().String(),
		DataschemaVersion: schemas.SchemaVersionV1,
	}
}
