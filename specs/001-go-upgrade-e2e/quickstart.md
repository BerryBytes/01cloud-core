# Quickstart: 001-go-upgrade-e2e

## Prerequisites
- Go 1.27.4 (`asdf install` reads `.tool-versions`; or `GOTOOLCHAIN=auto` fetches it)
- docker, kind, kubectl, helm on PATH
- Access to `github.com/berrybytes/01cloud-store` (GOPRIVATE if needed)

## Fast checks (no infra)
```bash
go build ./... && go vet ./... && make fmtcheck
golangci-lint run ./...
go test ./...
govulncheck ./...
```

## End-to-end
```bash
make e2e          # creates kind + RabbitMQ, runs worker, runs scenarios, tears down
make e2e-keep     # same, but leaves infra up for debugging (E2E_KEEP=1)
go test -tags e2e -v -timeout 20m ./test/e2e/... -run TestLifecycle/create   # one scenario
```

## Validation
- All scenarios PASS; `kind get clusters` and `docker ps` show no `01cc-e2e-*` leftovers.
- Worker log on failure: printed by the test, also at `$TMPDIR/01cc-e2e-*/worker.log` with E2E_KEEP=1.
