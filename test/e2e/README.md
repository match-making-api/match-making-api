# Matchmaking E2E / Integration Suite

Covers story **2509-005**: queue → match → completion → ratings/prizes and tournament lobby → join → start, with real **Kafka** and **MongoDB**.

## Scope

| Scenario | What is verified |
|----------|------------------|
| Solo queue → match → complete | `PlayerQueued`, `MatchCreated`, `MatchResultsCalculated`, `RatingsUpdated`, `PrizeDistributed` on Kafka; Mongo persistence for results/ratings/prizes |
| Tournament | Lobby create/join/start; `LOBBY_CREATED`, `PRIZE_POOL_CREATED`, `PLAYER_JOINED_TOURNAMENT`, prize lock update |
| Contract (no Docker) | `go test ./test/contract/...` — protojson round-trip for key schemas |

Out of scope: load/perf tests; full replay-api HTTP stack (optional later via 2511-001).

## Prerequisites

- Docker
- Go 1.25+
- Ports `29092` (Kafka) and `37019` (MongoDB) free

## Run locally

```bash
# From repo root
make e2e-up
make e2e-run
make e2e-down
```

Or manually:

```bash
docker compose -f test/e2e/docker-compose.e2e.yml up -d --wait

set KAFKA_BOOTSTRAP_SERVERS=127.0.0.1:29092
set MONGO_URI=mongodb://127.0.0.1:37019/matchmaking_e2e
set MONGO_DB_NAME=matchmaking_e2e

go test -tags=e2e ./test/e2e/... -count=1 -v -p 1 -vet=off

docker compose -f test/e2e/docker-compose.e2e.yml down -v
```

Contract tests (always, no infra):

```bash
go test ./test/contract/... -count=1 -vet=off
```

## Environment

| Variable | Default |
|----------|---------|
| `KAFKA_BOOTSTRAP_SERVERS` | `127.0.0.1:29092` (Redpanda) |
| `MONGO_URI` | `mongodb://127.0.0.1:37019/matchmaking_e2e` |
| `MONGO_DB_NAME` | `matchmaking_e2e` |
| `E2E_SKIP_INFRA` | unset; set `1` to skip |

## CI

Workflow: `.github/workflows/e2e-matchmaking.yml` — compose up → `make e2e-run` → compose down.
