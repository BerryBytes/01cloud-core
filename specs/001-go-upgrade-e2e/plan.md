# Implementation Plan: Go Toolchain Bump, Dependency Upgrade & End-to-End Test Suite

**Branch**: `enhance/go-version-bump-deps-upgrade` | **Date**: 2026-12-03 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/001-go-upgrade-e2e/spec.md`

## Summary

Move 01cloud-core from Go 1.23 (EOL) to Go 1.27.4, upgrade every dependency to its latest
same-major release (Helm SDK v3.16 → v3.22, k8s libs v0.31 → v0.37, etc.), repair the broken
golangci-lint v2 config, and add a hermetic E2E suite (`test/e2e`, build tag `e2e`) that spins up
`kind` + RabbitMQ, runs the real worker binary, publishes queue messages and asserts cluster
state. The E2E suite is built and proven green on the **pre-upgrade** code first, then re-run on the
upgraded code (spec US3 scenario 4).

## Technical Context

**Language/Version**: Go 1.27.4 (from 1.23.0). `go 1.27.0` + `toolchain go1.27.4` in go.mod.

**Primary Dependencies** (target versions, verified via `go list -m -u` on 2026-12-03):

| Module | From | To | Note |
|---|---|---|---|
| helm.sh/helm/v3 | v3.16.3 | v3.22.1 | built against k8s v0.37.1, requires go ≥ 1.26 |
| k8s.io/{api,apimachinery,client-go,cli-runtime} | v0.31.3 | v0.37.3 | lockstep |
| k8s.io/autoscaler/vertical-pod-autoscaler | v1.2.1 | v1.8.1 | |
| cloud.google.com/go/pubsub | v1.45.2 | v1.52.0 | v2 exists (new path) → deferred |
| cloud.google.com/go/firestore | v1.17.0 | v1.29.2 | |
| github.com/rabbitmq/amqp091-go | v1.10.0 | v1.17.0 | |
| github.com/sirupsen/logrus | v1.9.3 | v1.10.2 | |
| github.com/gosimple/slug | v1.14.0 | v1.15.0 | |
| sigs.k8s.io/yaml | v1.4.0 | v1.6.0 | |
| external-snapshotter/client/v6 | v6.3.0 | v6.3.0 | v8 exists → deferred |
| go-pg/pg/v9, gorilla/websocket, godotenv, pkg/errors, 01cloud-store | — | unchanged | already latest in major |

**Storage**: N/A (DB features excluded from E2E).

**Testing**: `go test` with build tag `e2e`; infra via `kind`, `docker` (RabbitMQ 4 management
image), `helm` CLI for chart packaging; assertions via client-go.

**Target Platform**: Linux container (alpine final image), Kubernetes clusters.

**Project Type**: Queue-driven worker service (RabbitMQ / Pub/Sub → Helm/K8s).

**Performance Goals**: Full E2E run < 15 min (SC-005).

**Constraints**: Hermetic: no cloud creds, no private registry, no user kubeconfig (Const. V).

**Scale/Scope**: ~60 queue handlers; E2E covers the 7 environment-lifecycle flows in FR-008.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | How |
|---|---|---|
| I. Green Build Gate | PASS | build/vet/fmtcheck/lint are the gate for each phase |
| II. Toolchain SSoT | PASS | go.mod, .tool-versions, Dockerfile, CI all → 1.27.4 |
| III. Conservative upgrades | PASS | same-major only; pubsub v2, snapshotter v8, helm v4, go-pg v10 deferred |
| IV. Real-infra E2E | PASS | kind + RabbitMQ, drive via queue, assert cluster state, `e2e` tag |
| V. Hermetic tests | PASS | local chart tgz, fake websocket server, generated kubeconfig, `.env.e2e` |

Post-design re-check: PASS (no deviations; Complexity Tracking empty).

## Project Structure

### Documentation (this feature)

```text
specs/001-go-upgrade-e2e/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/queue-messages.md
├── checklists/requirements.md
└── tasks.md
```

### Source Code (repository root)

```text
go.mod / go.sum / .tool-versions / Dockerfile / .golangci.yml / CHANGELOG.md   # Track A (upgrade)
src/**, utils/**, connection/**  (only where APIs changed)                       # Track A

test/e2e/                                                                         # Track B (E2E)
├── main_test.go        # TestMain: infra up/down, signal-safe teardown
├── infra.go            # kind cluster, RabbitMQ container, kubeconfig file
├── worker.go           # build + run worker binary with .env in temp dir
├── wsserver.go         # fake API websocket server capturing emitted messages
├── publisher.go        # AMQP publisher + collector for reply queues
├── payloads.go         # model.Environment builders for each scenario
├── lifecycle_test.go   # FR-008 scenarios
└── testdata/charts/e2e-app/   # tiny nginx-unprivileged chart
Makefile               # e2e, e2e-keep targets                                   # Track B
.github/workflows/e2e.yaml                                                       # Track B
```

**Structure Decision**: Single Go module; E2E lives in `test/e2e` as its own package, compiled
only with `-tags e2e`. Track A and Track B touch disjoint files, so they run in parallel.

## Complexity Tracking

None.
