# How to run matchmaking E2E tests

English guide for the integration / E2E suite (story 2509-005).

## What it covers

- Queue join → match → completion → ratings / prizes (Kafka + MongoDB)
- Tournament lobby → join → start (Kafka lobby/prize-pool topics)
- Optional contract tests for CloudEvents/protobuf schemas (`test/contract`)

## Local

```bash
make e2e-up
make e2e-run
make e2e-down
```

See `test/e2e/README.md` for env vars and details.

## CI

GitHub Actions workflow `e2e-matchmaking.yml` starts `test/e2e/docker-compose.e2e.yml`, runs `go test -tags=e2e ./test/e2e/...`, then tears down.
