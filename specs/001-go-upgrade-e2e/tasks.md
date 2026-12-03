# Tasks: Go Toolchain Bump, Dependency Upgrade & End-to-End Test Suite

**Input**: Design documents from `/specs/001-go-upgrade-e2e/`
**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/, quickstart.md

Two parallel tracks with disjoint files:
- **Track A (US1, US2)** — toolchain + dependency upgrade. Files: `go.mod`, `go.sum`, `.tool-versions`,
  `Dockerfile`, `.golangci.yml`, `CHANGELOG.md`, and any `src/** utils/** connection/** model/**`
  file needing API fixes. Runs in an isolated worktree.
- **Track B (US3, US4)** — E2E suite. Files: `test/e2e/**`, `Makefile`, `.github/workflows/e2e.yaml`,
  `.gitignore`. Built and proven on the **pre-upgrade** code.

## Format: `[ID] [P?] [Story] Description`

## Phase 1: Setup / Baseline

- [x] T001 Record baseline: `go build`, `go vet`, `golangci-lint` (current image v1.62) and
  `govulncheck ./...` output on pre-upgrade code into `specs/001-go-upgrade-e2e/baseline.md`

## Phase 2: User Story 3 — E2E suite on current code (Priority: P1) 🎯 MVP · Track B

**Goal**: one command spins up kind + RabbitMQ, runs the worker, drives FR-008 scenarios, tears down.
**Independent Test**: `make e2e` passes on pre-upgrade code; no leftover clusters/containers.

- [ ] T010 [US3] Tiny chart `test/e2e/testdata/charts/e2e-app/` (Deployment+Service,
  `nginxinc/nginx-unprivileged`, values: replicaCount, image.tag)
- [ ] T011 [P] [US3] `test/e2e/infra.go`: kind create/delete (unique name, refuse pre-existing),
  kubeconfig to temp file, RabbitMQ container on random port with readiness wait, `kind load` not needed
- [ ] T012 [P] [US3] `test/e2e/wsserver.go`: fake API websocket server recording messages per room
- [ ] T013 [P] [US3] `test/e2e/publisher.go`: AMQP publish to queue; optional consume of reply queues
- [ ] T014 [US3] `test/e2e/worker.go`: `go build` worker to temp dir, write `.env`
  (MESSAGE_TYPE=rabbitmq, RABBITMQ_URL, API_SERVER, API_LOCAL_URL, API_SECRET, HELM_DRIVER=secret),
  run with CWD=temp dir, capture log, wait until "listening" log line, dump log on failure
- [ ] T015 [US3] `test/e2e/payloads.go`: `model.Environment` builders per contracts/queue-messages.md
  (read `model/model.go`, `utils.GetNamespace`, `utils.GetReleaseId` and each handler for required fields)
- [ ] T016 [US3] `test/e2e/main_test.go`: TestMain with `//go:build e2e`, Up/Down, SIGINT/SIGTERM-safe
  teardown, `E2E_KEEP=1`
- [ ] T017 [US3] `test/e2e/lifecycle_test.go`: ordered subtests create → upgrade → list-revision →
  rollback → deactivate/activate → destroy, polling cluster state with bounded timeouts
- [ ] T018 [US3] Run suite against pre-upgrade code until green; record result in `baseline.md`.
  Any product bug found is reported, not silently worked around in the test.

## Phase 3: User Story 4 — Fast default tests + CI (Priority: P2) · Track B

- [ ] T020 [P] [US4] `Makefile`: `e2e`, `e2e-keep`, `vuln` targets; `help` updated
- [ ] T021 [P] [US4] `.github/workflows/e2e.yaml`: on PR + accepted branch prefixes, setup-go from
  `.tool-versions`, install kind/helm, `make e2e`, upload worker log on failure
- [ ] T022 [US4] Verify `go test ./...` passes with no infra and does not compile `test/e2e`

## Phase 4: User Story 1 — Supported toolchain (Priority: P1) · Track A

- [x] T030 [US1] `go.mod`: `go 1.27.0`, `toolchain go1.27.4`; `.tool-versions`: `golang 1.27.4`
- [x] T031 [US1] `Dockerfile`: base `golang:1.27.4-alpine` (or bookworm), install pinned golangci-lint v2
  in lint stage; `as`→`AS` casing; keep `--mount=type=ssh` for private module
- [x] T032 [US1] `.golangci.yml`: convert to valid v2 schema (`golangci-lint migrate`), keep linter set

## Phase 5: User Story 2 — Upgraded dependencies (Priority: P1) · Track A

- [x] T040 [US2] Upgrade helm v3.22.1 and k8s.io/* v0.37.3 together; fix compile errors
- [x] T041 [US2] Upgrade remaining direct deps per plan table; `go get -u ./...` for indirect within major
- [x] T042 [US2] Fix deprecations flagged by `go vet` / staticcheck from new APIs
  (e.g. `wait.Poll*` → context variants, `SnapshotStatus`, client-go `ExecutorFor*`)
- [x] T043 [US2] `go mod tidy` clean; build/vet/fmtcheck/lint green; `govulncheck` after → `baseline.md`
- [x] T044 [US2] `CHANGELOG.md`: toolchain + dependency table + deferred majors (research R3)

## Phase 6: Polish & Cross-Cutting

- [ ] T050 Merge Track A into the branch; run `make e2e` on upgraded code → all scenarios pass (US3 #4)
- [ ] T051 Verify no leftover `01cc-e2e-*` clusters/containers (SC-006); record timing (SC-005)
- [ ] T052 Run `/speckit-converge`

## Dependencies & Execution Order

- T001 first. Then Track A (T030–T044) ‖ Track B (T010–T022) in parallel.
- T050 depends on both tracks. T051–T052 last.
