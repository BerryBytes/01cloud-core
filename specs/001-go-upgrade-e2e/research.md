# Research: 001-go-upgrade-e2e

## R1. Target Go version
- **Decision**: Go 1.27.4.
- **Rationale**: `go.dev/dl` lists go1.27.4 and go1.26.11 as the supported releases (2026-12-03).
  Helm v3.22.1 and client-go v0.37.3 both require go ≥ 1.26.
- **Alternatives**: 1.26.11 (works, but leaves ~6 months less support).

## R2. Kubernetes / Helm alignment
- **Decision**: helm v3.22.1 + k8s.io/* v0.37.3.
- **Rationale**: helm v3.22.1 go.mod pins k8s v0.37.1; patch-level bump within the same minor is safe.
- **Alternatives**: Helm v4 — new major (Const. III), deferred.

## R3. Major versions deliberately skipped
| Module | Available major | Reason deferred |
|---|---|---|
| helm.sh/helm/v3 | v4 | SDK API redesign |
| cloud.google.com/go/pubsub | v2 | new import path, client API changes |
| external-snapshotter/client/v6 | v8 | new import path, CRD versions |
| go-pg/pg/v9 | v10 | ORM API changes; project is archived upstream — consider bun |

## R4. golangci-lint
- **Decision**: Use latest golangci-lint v2 release that supports Go 1.27; fix `.golangci.yml`, which
  declares `version: "2"` but uses v1 keys (`linters-settings`, `issues.exclude-rules`,
  `exclude-dirs`). Run `golangci-lint migrate` then hand-review. Keep the current
  enabled/disabled linter set (no new findings introduced as a side effect).
- **Dockerfile**: base the build on `golang:1.27.4` and install golangci-lint in the lint stage,
  so Go version is not dictated by the linter image (Const. II).

## R5. How the worker consumes work (E2E entrypoint)
- `main.go` subscribes one queue per handler name (`utils/constants`), e.g. `create-release`.
- `MESSAGE_TYPE=rabbitmq` + `RABBITMQ_URL` selects AMQP; queues are declared non-durable, auto-ack.
- Body = JSON of `model.Environment` (via `utils.GetEnv`).
- `godotenv.Load()` is fatal if `.env` is missing → the harness runs the binary with CWD = temp dir
  containing a generated `.env`.

## R6. Cluster access
- `utils.InitCluster` uses `Application.Cluster.ConfigPath` (kubeconfig file path) → harness writes
  `kind get kubeconfig` to a temp file and puts its path in every payload.

## R7. Chart source
- `CreateRelease` reads `<PluginVersion.Url>/<Application.Plugin.Name>-<PluginVersion.Version>.tgz`
  from local disk → harness runs `helm package testdata/charts/e2e-app -d <tmp>` and sets `Url=<tmp>`.
  No chart repo or network needed.

## R8. Status / side channels
- Progress is written to a websocket at `$API_SERVER/ws-server?room=env-<id>&token=...`.
  → harness serves a fake websocket server (httptest + gorilla/websocket) and records messages,
  which also serve as secondary assertions.
- Errors are published back to the queue (`helper.SendErrorMessage`) → harness may consume them.
- `API_LOCAL_URL` is only used in generated CronJob curl commands; point it at the fake server.

## R9. Infra naming & safety
- kind cluster name `01cc-e2e-<random6>`; RabbitMQ container `01cc-e2e-rmq-<random6>` on a random
  host port. Teardown in `TestMain` defer + SIGINT/SIGTERM handler. `E2E_KEEP=1` skips teardown for
  debugging. Pre-existing names → fail, never delete (spec edge case).
