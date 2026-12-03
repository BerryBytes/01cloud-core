# Feature Specification: Go Toolchain Bump, Dependency Upgrade & End-to-End Test Suite

**Feature Branch**: `enhance/go-version-bump-deps-upgrade`

**Created**: 2026-12-03

**Status**: Draft

**Input**: User description: "Version bump for this golang project and packages upgrade and need to do
end to end testing"

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Maintainer runs a supported, secure toolchain (Priority: P1)

A maintainer of 01cloud-core wants the project built with a language toolchain that still receives
upstream security fixes, so the worker that manages customer clusters is not shipped on an
end-of-life runtime. The toolchain version is declared once and honoured identically by local
development, container images, and CI.

**Why this priority**: The current toolchain line is out of upstream support; every other
improvement builds on a supported toolchain.

**Independent Test**: Check out the branch, run the standard build, vet, format and lint commands
locally and in the container build; all succeed and all report the same toolchain version.

**Acceptance Scenarios**:

1. **Given** a fresh clone, **When** a contributor builds with the version declared in the
   repository's tool-version file, **Then** the build and static checks pass without
   downloading a different toolchain.
2. **Given** the container image build, **When** it runs, **Then** it uses the same toolchain
   version as local development and the lint stage passes.

---

### User Story 2 - Maintainer runs current, patched dependencies (Priority: P1)

A maintainer wants all third-party libraries moved to their latest releases within their
current major version, so known vulnerabilities and bugs are fixed without a risky rewrite.

**Why this priority**: Outdated libraries carry known vulnerabilities; this is the core of
the request.

**Independent Test**: The dependency manifest shows upgraded versions, the vulnerability scanner
reports no reachable known vulnerabilities that a within-major upgrade can fix, and the
project builds and passes static checks.

**Acceptance Scenarios**:

1. **Given** the upgraded dependency manifest, **When** the dependency tidy step runs,
   **Then** it produces no further changes.
2. **Given** the upgraded code, **When** the vulnerability scan runs, **Then** every finding
   that is fixable within the current major version has been fixed; remaining findings are
   listed with a reason.
3. **Given** a library whose newest release is a new major version, **When** the upgrade is
   performed, **Then** that library stays on its current major line and the skipped major
   upgrade is recorded as follow-up work.

---

### User Story 3 - Maintainer proves real behaviour end-to-end (Priority: P1)

A maintainer wants an automated end-to-end suite that starts a throw-away cluster and message
broker, runs the real worker, sends it the same kind of requests the platform sends in
production, and checks that the cluster ends up in the expected state, so upgrades can be
merged with confidence.

**Why this priority**: The repository has no automated tests at all; without them the upgrade
in Stories 1–2 cannot be shown to be safe.

**Independent Test**: Run one command on a machine with a container runtime; the suite creates
its infrastructure, runs all scenarios, reports pass/fail per scenario, and removes the
infrastructure.

**Acceptance Scenarios**:

1. **Given** no pre-existing cluster, **When** the maintainer runs the e2e command, **Then**
   a disposable cluster and broker are created, the worker is started against them, and both
   are removed when the run ends (pass or fail).
2. **Given** the worker is running, **When** a "create release" request for an application
   environment is published, **Then** the corresponding workload appears in the cluster and
   becomes ready.
3. **Given** a released environment, **When** "upgrade", "list revisions", "rollback" and
   "destroy" requests are published in turn, **Then** the cluster reflects each change
   (new revision, revision history, previous revision restored, resources removed).
4. **Given** the suite was run against the pre-upgrade code, **When** it is run against the
   upgraded code, **Then** the same scenarios pass on both, demonstrating no behaviour
   regression.

---

### User Story 4 - Contributors and CI run fast checks by default (Priority: P2)

A contributor running the normal test command gets fast, infrastructure-free unit tests;
the heavy end-to-end suite runs only when explicitly requested, and CI can run it as a
separate job.

**Why this priority**: Keeps everyday feedback fast while still making e2e available.

**Independent Test**: The default test command completes without a cluster; the e2e command is
a separate, documented target; a CI workflow runs the e2e suite.

**Acceptance Scenarios**:

1. **Given** no container runtime, **When** the default test command runs, **Then** it
   passes and does not attempt to create infrastructure.
2. **Given** a pull request, **When** CI runs, **Then** an e2e job executes the suite and
   publishes its result.

### Edge Cases

- A dependency upgrade introduces a compile-time API change: the code is adapted, not pinned
  back, unless the change is a major-version migration.
- Two libraries require incompatible versions of a shared dependency (e.g. the cluster client
  libraries vs. the package-manager SDK): the highest mutually compatible version is chosen
  and the reason recorded.
- The e2e run is interrupted (Ctrl-C, timeout): the cluster and broker are still torn down.
- A local cluster with the same name already exists: the suite fails clearly rather than
  reusing or deleting someone else's cluster.
- The worker fails to start (bad config): the suite fails fast with the worker's log output.
- A private module dependency is unavailable to an anonymous contributor: documented as a
  prerequisite.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The project MUST declare a single, currently upstream-supported toolchain
  version, used identically by the dependency manifest, tool-version file, container build
  images, and CI.
- **FR-002**: All direct and indirect dependencies MUST be upgraded to their latest release
  within their current major version, subject to mutual compatibility.
- **FR-003**: Cluster-client libraries MUST all be on the same minor version, compatible with
  the package-manager SDK in use.
- **FR-004**: Source code MUST be adapted to any deprecations or API changes so that build,
  vet, format and lint checks pass with zero new suppressions.
- **FR-005**: The linter version MUST be updated to one that supports the chosen toolchain.
- **FR-006**: A vulnerability scan MUST be run before and after the upgrade and both results
  recorded.
- **FR-007**: An end-to-end suite MUST create a disposable cluster and message broker,
  start the worker from source with a committed non-secret configuration, and tear everything
  down afterwards.
- **FR-008**: The e2e suite MUST cover at least: worker startup and broker connection;
  create release; upgrade release; list revisions; rollback release; destroy release;
  environment activate/deactivate (scale to zero and back).
- **FR-009**: E2E assertions MUST be made against observable cluster state, with bounded
  wait timeouts.
- **FR-010**: The e2e suite MUST be excluded from the default test command and runnable via a
  single documented command.
- **FR-011**: A CI workflow MUST run the e2e suite.
- **FR-012**: The changelog MUST record the toolchain bump, notable dependency upgrades, and
  any skipped major-version upgrades.

### Key Entities

- **Toolchain version**: the single declared language version and the places it must match.
- **Dependency upgrade record**: library, old version, new version, or skip reason.
- **E2E scenario**: request type sent to the worker, input payload, expected cluster state,
  timeout.
- **Test environment**: disposable cluster + broker + running worker, with lifecycle
  (create → use → destroy).

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 100% of toolchain version declarations in the repository name the same version,
  and that version is within upstream support on 2026-12-03.
- **SC-002**: 0 direct dependencies remain behind their latest same-major release, except
  those listed with a recorded compatibility reason.
- **SC-003**: The number of known vulnerabilities reachable from the code is equal to or lower
  than before the upgrade, and every remaining one has a recorded reason.
- **SC-004**: All e2e scenarios (FR-008) pass against the upgraded code in a single run.
- **SC-005**: A full e2e run, including infrastructure creation and teardown, completes in
  under 15 minutes on a typical developer machine.
- **SC-006**: After any e2e run (pass, fail or interrupt), 0 test clusters or broker
  containers are left running.

## Assumptions

- "Version bump" means the language toolchain version (and the linter that depends on it); the
  application's own release version is not changed in this feature.
- Major-version migrations (e.g. package-manager SDK v3 → v4, ORM v9 → v10, snapshot client
  v6 → v8) are out of scope and will be recorded as follow-up specs, per Constitution III.
- E2E uses the RabbitMQ broker mode; the managed cloud Pub/Sub mode is not exercised
  end-to-end because it needs cloud credentials (Constitution V). The broker abstraction is
  shared, so request handling is still covered.
- The database-backed features are optional per the sample env and are excluded from e2e.
- E2E uses a small public chart as the deployed application; no private registry is needed.
- The private `01cloud-store` module stays at its current version unless a newer tag exists.
