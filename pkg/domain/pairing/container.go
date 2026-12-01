package pairing

import (
	"sync"

	"github.com/golobby/container/v3"
	game_out "github.com/leet-gaming/match-making-api/pkg/domain/game/ports/out"
	pairing_entities "github.com/leet-gaming/match-making-api/pkg/domain/pairing/entities"
	pairing_in "github.com/leet-gaming/match-making-api/pkg/domain/pairing/ports/in"
	pairing_out "github.com/leet-gaming/match-making-api/pkg/domain/pairing/ports/out"
	"github.com/leet-gaming/match-making-api/pkg/domain/pairing/usecases"
	pairing_value_objects "github.com/leet-gaming/match-making-api/pkg/domain/pairing/value-objects"
	schedules_in_ports "github.com/leet-gaming/match-making-api/pkg/domain/schedules/ports/in"
	"github.com/leet-gaming/match-making-api/pkg/infra/billing"
	"github.com/leet-gaming/match-making-api/pkg/infra/cache"
	"github.com/leet-gaming/match-making-api/pkg/infra/config"
	"github.com/leet-gaming/match-making-api/pkg/infra/kafka"
	"github.com/redis/go-redis/v9"
)

// mockPoolReader is a simple in-memory implementation for development
type mockPoolReader struct {
	mu    sync.RWMutex
	pools map[string]*pairing_entities.Pool
}

func (m *mockPoolReader) FindPool(criteria *pairing_value_objects.Criteria) (*pairing_entities.Pool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// Simple implementation - create a key based on criteria
	key := ""
	if criteria.GameID != nil {
		key += criteria.GameID.String()
	}
	if criteria.Region != nil {
		key += "-" + criteria.Region.Slug
	}

	if pool, exists := m.pools[key]; exists {
		return pool, nil
	}
	return nil, nil
}

// mockPoolWriter is a simple in-memory implementation for development
type mockPoolWriter struct {
	reader *mockPoolReader
}

func (m *mockPoolWriter) Save(pool *pairing_entities.Pool) (*pairing_entities.Pool, error) {
	m.reader.mu.Lock()
	defer m.reader.mu.Unlock()

	if m.reader.pools == nil {
		m.reader.pools = make(map[string]*pairing_entities.Pool)
	}

	// For now, use a simple key - in real implementation this would be based on criteria
	// Since Pool doesn't store criteria, we'll use a default key for development
	key := "default-pool"
	m.reader.pools[key] = pool
	return pool, nil
}

// Inject initializes and registers pairing-related dependencies in the provided container.
//
// Parameters:
//   - container: A container.Container object used as a dependency injection container.
//
// Returns:
//   An error if any initialization or registration fails, otherwise nil.
func Inject(c container.Container) error {
	// Register PartyScheduleMatcher use case
	if err := c.Singleton(func(scheduleReader schedules_in_ports.PartyScheduleReader) (pairing_in.PartyScheduleMatcher, error) {
		return usecases.NewPartyScheduleMatcher(scheduleReader), nil
	}); err != nil {
		return err
	}

	// Register mock PoolReader and PoolWriter for development
	mockReader := &mockPoolReader{}
	if err := c.Singleton(func() pairing_out.PoolReader {
		return mockReader
	}); err != nil {
		return err
	}

	if err := c.Singleton(func() pairing_out.PoolWriter {
		return &mockPoolWriter{reader: mockReader}
	}); err != nil {
		return err
	}

	// Register ActiveQueueStore — backed by Redis/Dragonfly for distributed access (#22)
	if err := c.Singleton(func(redisClient *redis.Client) pairing_out.ActiveQueueStore {
		return cache.NewRedisActiveQueueStore(redisClient)
	}); err != nil {
		return err
	}

	// Register ServerAllocationQueueStore — queue for matches waiting for server (#queue-for-server)
	if err := c.Singleton(func(redisClient *redis.Client) pairing_out.ServerAllocationQueueStore {
		return cache.NewRedisServerAllocationQueueStore(redisClient)
	}); err != nil {
		return err
	}

	// Register ServerAllocationEnqueuer — enqueues matches and broadcasts WaitingForServer
	if err := c.Singleton(func(
		queueStore pairing_out.ServerAllocationQueueStore,
		eventPublisher *kafka.EventPublisher,
	) *usecases.ServerAllocationEnqueuerImpl {
		return usecases.NewServerAllocationEnqueuer(queueStore, eventPublisher)
	}); err != nil {
		return err
	}

	// Register MatchmakingEventConsumer
	if err := c.Singleton(func(
		addAndFindNextPair *usecases.AddAndFindNextPairUseCase,
		eventPublisher *kafka.EventPublisher,
		regionReader game_out.RegionReader,
		poolReader pairing_out.PoolReader,
		poolWriter pairing_out.PoolWriter,
		aqStore pairing_out.ActiveQueueStore,
		serverAllocEnqueuer *usecases.ServerAllocationEnqueuerImpl,
		cfg config.Config,
		subClient billing.SubscriptionServiceClient,
	) *usecases.MatchmakingEventConsumer {
		consumer := usecases.NewMatchmakingEventConsumer(addAndFindNextPair, eventPublisher, regionReader, poolReader, poolWriter, aqStore, serverAllocEnqueuer)
		consumer.SetDualWrite(cfg.DualWrite)
		if cfg.Api.Subscription != "" && subClient != nil {
			consumer.SetSubscriptionLookup(billing.NewQueueSubscriptionLookup(subClient))
		}
		return consumer
	}); err != nil {
		return err
	}

	// Register PlayerQueuedConsumer — consumes matchmaking command events from matchmaking.commands topic.
	// Wires HandlePlayerQueuedProto and HandlePlayerLeftQueueProto as domain handlers.
	if err := c.Singleton(func(
		client *kafka.Client,
		eventConsumer *usecases.MatchmakingEventConsumer,
	) *kafka.PlayerQueuedConsumer {
		groupID := "match-making-api-commands"
		return kafka.NewPlayerQueuedConsumer(
			client,
			groupID,
			eventConsumer.HandlePlayerQueuedProto,
			eventConsumer.HandlePlayerLeftQueueProto,
		)
	}); err != nil {
		return err
	}

	// Register QueueStatusTicker — periodic broadcaster of queue position updates (#22)
	if err := c.Singleton(func(
		aqStore pairing_out.ActiveQueueStore,
		poolReader pairing_out.PoolReader,
		regionReader game_out.RegionReader,
		eventPublisher *kafka.EventPublisher,
	) *usecases.QueueStatusTicker {
		cfg := usecases.DefaultQueueStatusTickerConfig()
		return usecases.NewQueueStatusTicker(aqStore, poolReader, regionReader, eventPublisher, cfg)
	}); err != nil {
		return err
	}

	// Register ConsistencyChecker / ConsistencyTicker — legacy vs new-path drift monitor (2509-002)
	if err := c.Singleton(func(
		legacy pairing_out.LegacySessionReader,
		aqStore pairing_out.ActiveQueueStore,
		cfg config.Config,
	) *usecases.ConsistencyChecker {
		return usecases.NewConsistencyChecker(legacy, aqStore, cfg.Consistency.DriftAlertThreshold)
	}); err != nil {
		return err
	}
	if err := c.Singleton(func(
		checker *usecases.ConsistencyChecker,
		cfg config.Config,
	) *usecases.ConsistencyTicker {
		return usecases.NewConsistencyTicker(checker, cfg.Consistency)
	}); err != nil {
		return err
	}

	// Register ServerAllocatedHandler — processes ServerAllocated, broadcasts MatchReady (#26)
	if err := c.Singleton(func(eventPublisher *kafka.EventPublisher) *usecases.ServerAllocatedHandler {
		return usecases.NewServerAllocatedHandler(eventPublisher) // EventPublisher implements WebSocketBroadcastPublisher
	}); err != nil {
		return err
	}

	// Register ServerAllocatedConsumer — consumes matchmaking.server.allocated
	if err := c.Singleton(func(
		client *kafka.Client,
		handler *usecases.ServerAllocatedHandler,
	) *kafka.ServerAllocatedConsumer {
		groupID := "match-making-api-server-allocated"
		return kafka.NewServerAllocatedConsumer(client, groupID, handler.Handle)
	}); err != nil {
		return err
	}

	// Register MatchStartedHandler — processes MatchStarted, broadcasts to participants (#27)
	if err := c.Singleton(func(eventPublisher *kafka.EventPublisher) *usecases.MatchStartedHandler {
		return usecases.NewMatchStartedHandler(eventPublisher)
	}); err != nil {
		return err
	}

	// Register ServerAllocationTimeoutWorker — abandons matches waiting too long for server (#queue-for-server)
	if err := c.Singleton(func(
		queueStore pairing_out.ServerAllocationQueueStore,
		eventPublisher *kafka.EventPublisher,
	) *usecases.ServerAllocationTimeoutWorker {
		cfg := usecases.DefaultServerAllocationTimeoutConfig()
		return usecases.NewServerAllocationTimeoutWorker(queueStore, eventPublisher, cfg)
	}); err != nil {
		return err
	}

	// Register MatchStartedConsumer — consumes matchmaking.match.started
	if err := c.Singleton(func(
		client *kafka.Client,
		handler *usecases.MatchStartedHandler,
	) *kafka.MatchStartedConsumer {
		groupID := "match-making-api-match-started"
		return kafka.NewMatchStartedConsumer(client, groupID, handler.Handle)
	}); err != nil {
		return err
	}

	// Register MatchCompletedHandler — processes MatchCompleted, persists, produces MatchResultsCalculated
	if err := c.Singleton(func(
		repo pairing_out.MatchResultRepository,
		eventPublisher *kafka.EventPublisher,
	) *usecases.MatchCompletedHandler {
		return usecases.NewMatchCompletedHandler(repo, eventPublisher)
	}); err != nil {
		return err
	}

	// Register MatchCompletedConsumer — consumes matchmaking.matches.completed
	if err := c.Singleton(func(
		client *kafka.Client,
		handler *usecases.MatchCompletedHandler,
	) *kafka.MatchCompletedConsumer {
		groupID := "match-making-api-match-completed"
		return kafka.NewMatchCompletedConsumer(client, groupID, handler.Handle)
	}); err != nil {
		return err
	}

	// Register RatingsUpdatedHandler — processes MatchResultsCalculated, computes ratings, produces RatingsUpdated
	if err := c.Singleton(func(
		ratingRepo pairing_out.PlayerRatingRepository,
		processedStore pairing_out.RatingsProcessedStore,
		eventPublisher *kafka.EventPublisher,
	) *usecases.RatingsUpdatedHandler {
		return usecases.NewRatingsUpdatedHandler(ratingRepo, processedStore, eventPublisher, nil)
	}); err != nil {
		return err
	}

	// Register MatchResultsCalculatedConsumer — consumes matchmaking.matches.results (Protobuf)
	if err := c.Singleton(func(
		client *kafka.Client,
		handler *usecases.RatingsUpdatedHandler,
	) *kafka.MatchResultsCalculatedConsumer {
		groupID := "match-making-api-ratings-updater"
		return kafka.NewMatchResultsCalculatedConsumer(client, groupID, handler.Handle)
	}); err != nil {
		return err
	}

	// Prize distribution: resolve amounts from lobby prize pool (falls back to skip when absent)
	if err := c.Singleton(func(reader pairing_out.LobbyPrizePoolReader) pairing_out.PrizeAmountResolver {
		return usecases.NewLobbyPrizePoolResolver(reader)
	}); err != nil {
		return err
	}

	// Register PrizeDistributionHandler — processes MatchResultsCalculated, produces PrizeDistributed
	if err := c.Singleton(func(
		prizeResolver pairing_out.PrizeAmountResolver,
		distributedStore pairing_out.PrizesDistributedStore,
		eventPublisher *kafka.EventPublisher,
	) *usecases.PrizeDistributionHandler {
		return usecases.NewPrizeDistributionHandler(prizeResolver, distributedStore, eventPublisher)
	}); err != nil {
		return err
	}

	// Register PrizeDistributionConsumer — consumes matchmaking.matches.results (prize flow)
	if err := c.Singleton(func(
		client *kafka.Client,
		handler *usecases.PrizeDistributionHandler,
	) *kafka.PrizeDistributionConsumer {
		groupID := "match-making-api-prize-distributor"
		return kafka.NewPrizeDistributionConsumer(client, groupID, handler.Handle)
	}); err != nil {
		return err
	}

	// Register AnalyticsTrackedHandler — processes MatchResultsCalculated, produces AnalyticsTracked (#32)
	if err := c.Singleton(func(
		trackedStore pairing_out.AnalyticsTrackedStore,
		eventPublisher *kafka.EventPublisher,
	) *usecases.AnalyticsTrackedHandler {
		return usecases.NewAnalyticsTrackedHandler(trackedStore, eventPublisher)
	}); err != nil {
		return err
	}

	// Register AnalyticsTrackedConsumer — consumes matchmaking.matches.results (analytics flow)
	if err := c.Singleton(func(
		client *kafka.Client,
		handler *usecases.AnalyticsTrackedHandler,
	) *kafka.AnalyticsTrackedConsumer {
		groupID := "match-making-api-analytics-tracker"
		return kafka.NewAnalyticsTrackedConsumer(client, groupID, handler.Handle)
	}); err != nil {
		return err
	}

	return nil
}
