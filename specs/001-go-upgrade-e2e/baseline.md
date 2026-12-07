# Baseline (pre-upgrade, commit 803ba22, 2026-12-03)

| Check | Result |
|---|---|
| Go toolchain | go1.23.2 local, `go 1.23` in go.mod, `golang 1.23.0` in .tool-versions (drift) |
| `go build ./...` | PASS |
| `go vet ./...` | PASS |
| Unit tests | none exist (0 `_test.go` files) |
| `.golangci.yml` | invalid: declares `version: "2"` but uses v1 keys |
| `govulncheck ./...` | **90 reachable vulnerabilities in 12 modules + stdlib** (full output: `govulncheck-before.txt`) |

Main sources: Go stdlib 1.23 (net/http, crypto/tls, crypto/x509, html/template), amqp091-go v1.10.0,
golang.org/x/net v0.30.0, containerd v1.7.23, klauspost/compress v1.16.7.

## E2E baseline
_(filled by Track B, T018)_

## After upgrade (Track A, verified by lead)

| Check | Result |
|---|---|
| Toolchain | go1.27.4 in go.mod (`go 1.27.0` + `toolchain go1.27.4`), .tool-versions, Dockerfile `GO_VERSION` |
| build / vet / gofmt / `go mod tidy` | PASS / PASS / clean / no diff |
| golangci-lint v2.15.0 | config verify PASS, 0 issues |
| `govulncheck ./...` | **1 reachable** (was 90): GO-2025-3764 in go-pg/pg/v9 v9.2.1, no fix in v9 → needs go-pg v10/bun migration (deferred major) |
| Docker image build | NOT RUN: needs `--ssh default` for private module; `docker buildx build --check` clean |

Code changes: `src/hpa_handler.go` autoscaling/v2beta2 → v2 (v2beta2 removed from k8s.io/api 0.37 and
from clusters ≥1.26); VPA `Auto` → `Recreate` (Auto deprecated, documented as equivalent).
Re-pin: `k8s.io/kube-openapi` held at a k8s-0.37-compatible pseudo-version (go get -u pulled a 0.38 one).
