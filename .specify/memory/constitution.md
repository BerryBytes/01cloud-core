<!--
Sync Impact Report
- Version change: (template) → 1.0.0
- Principles defined: I. Green Build Gate, II. Toolchain Single Source of Truth,
  III. Conservative Dependency Upgrades, IV. End-to-End Verification on Real Infrastructure,
  V. Hermetic, Secret-Free Tests
- Added sections: Technology Constraints, Development Workflow & Quality Gates, Governance
- Removed sections: none
- Deferred TODOs: none
-->

# 01cloud-core Constitution

## Core Principles

### I. Green Build Gate

Every change MUST leave `go build ./...`, `go vet ./...`, `gofmt` (via `make fmtcheck`) and
`golangci-lint run ./...` passing. A change that breaks any of these is not mergeable,
regardless of what else it fixes.
Rationale: 01cloud-core is a long-running worker that drives production clusters; a broken
build cannot be hot-fixed safely.

### II. Toolchain Single Source of Truth

The Go version MUST be identical across `go.mod` (`go` and `toolchain` directives),
`.tool-versions`, the `Dockerfile` base images, and CI. Bumping Go in one place without the
others is forbidden. The chosen Go release MUST be a currently supported upstream release
(one of the two most recent minor versions).
Rationale: drift between local, image and CI toolchains causes "works on my machine" failures.

### III. Conservative Dependency Upgrades

Dependencies MUST be upgraded to the latest patch/minor release within their current major
version by default. A major-version migration (new import path or documented breaking API,
e.g. Helm v3 → v4, go-pg v9 → v10) MUST be justified in its own spec, and is out of scope
for routine bumps. Kubernetes libraries (`k8s.io/*`) MUST move in lockstep to the same minor,
and that minor MUST be compatible with the vendored Helm SDK's Kubernetes requirement.
`go mod tidy` MUST produce no diff after an upgrade.
Rationale: small, reviewable diffs keep upgrades revertible.

### IV. End-to-End Verification on Real Infrastructure

Behavior that touches Kubernetes, Helm or the message queue MUST be verified end-to-end
against real components: a disposable `kind` cluster and a real RabbitMQ broker. E2E tests
MUST drive the service through its public entrypoint (queue messages handled by `main`)
and assert on observable cluster state, not on internal calls. E2E tests MUST live behind
the `e2e` build tag so `go test ./...` stays fast and infrastructure-free.
Rationale: mocks of client-go/Helm hide exactly the breakage that dependency upgrades cause.

### V. Hermetic, Secret-Free Tests

Tests MUST NOT require cloud credentials, private registries, GCP Pub/Sub, or a developer's
kubeconfig. All infrastructure is created by the test harness and torn down afterwards, even
on failure. Configuration comes from a committed, non-secret env file.
Rationale: 01cloud-core is open source; any contributor must be able to run the suite.

## Technology Constraints

- Language: Go (single module `01cloud-core`).
- Key SDKs: `k8s.io/client-go`, `helm.sh/helm/v3`, `github.com/rabbitmq/amqp091-go`,
  `cloud.google.com/go/pubsub`, `github.com/go-pg/pg/v9`, `github.com/berrybytes/01cloud-store`.
- E2E tooling: `kind`, `kubectl`, `docker`, `helm` CLI; RabbitMQ runs as a container.
- Lint config: `.golangci.yml`; the golangci-lint version MUST support the chosen Go version.

## Development Workflow & Quality Gates

- Branches follow the prefixes in `.github/workflows/lint.yaml` (`feat/`, `fix/`, `chore/`-style
  work goes under an accepted prefix).
- Commits follow Conventional Commits as enforced by `commitlint.config.*`.
- Each Spec Kit phase (spec, plan, tasks, each implementation phase) SHOULD be committed
  separately so reviewers can follow the trail in `specs/`.
- Merge gate: Principle I checks + unit tests + the E2E suite (`make e2e`) all green.

## Governance

This constitution supersedes ad-hoc practice for this repository. Amendments require a PR
that updates this file, states the semantic version bump (MAJOR: principle removed or
redefined; MINOR: principle/section added or materially expanded; PATCH: wording), and
updates `Last Amended`. Reviewers MUST check plans and PRs against the Core Principles;
any deviation MUST be recorded in the plan's Complexity Tracking table with justification.

**Version**: 1.0.0 | **Ratified**: 2026-12-03 | **Last Amended**: 2026-12-03
