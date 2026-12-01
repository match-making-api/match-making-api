package mongodb

import (
	"log/slog"

	"github.com/golobby/container/v3"
	pairing_out "github.com/leet-gaming/match-making-api/pkg/domain/pairing/ports/out"
	"github.com/leet-gaming/match-making-api/pkg/infra/config"
	"go.mongodb.org/mongo-driver/mongo"
)

// InjectLobbyPrizePoolReader registers LobbyPrizePoolReader as a singleton.
func InjectLobbyPrizePoolReader(c container.Container) error {
	err := c.Singleton(func(client *mongo.Client, cfg config.Config) pairing_out.LobbyPrizePoolReader {
		return NewLobbyPrizePoolReader(client, cfg.MongoDB.DBName)
	})
	if err != nil {
		slog.Error("Failed to register LobbyPrizePoolReader")
		return err
	}
	return nil
}
