# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Changed

- Go toolchain upgraded from 1.23 to 1.27.4 (`go.mod`: `go 1.27.0` + `toolchain go1.27.4`; `.tool-versions`: `golang 1.27.4`).
- Dockerfile now builds on `golang:1.27.4-bookworm` instead of `golangci/golangci-lint:v1.62`; the lint stage installs a pinned golangci-lint `v2.15.0`. Stage names use `AS` consistently.
- Dependencies upgraded to the latest release within their current major version:

  | Module | From | To |
  | --- | --- | --- |
  | helm.sh/helm/v3 | v3.16.3 | v3.22.1 |
  | k8s.io/api, apimachinery, client-go, cli-runtime | v0.31.3 | v0.37.3 |
  | k8s.io/autoscaler/vertical-pod-autoscaler | v1.2.1 | v1.8.1 |
  | cloud.google.com/go/pubsub | v1.45.2 | v1.52.0 |
  | cloud.google.com/go/firestore | v1.17.0 | v1.29.2 |
  | github.com/rabbitmq/amqp091-go | v1.10.0 | v1.17.0 |
  | github.com/sirupsen/logrus | v1.9.3 | v1.10.2 |
  | github.com/gosimple/slug | v1.14.0 | v1.15.0 |
  | sigs.k8s.io/yaml | v1.4.0 | v1.6.0 |
  | golang.org/x/net (indirect) | v0.30.0 | v0.63.0 |
  | golang.org/x/crypto (indirect) | v0.28.0 | v0.59.0 |
  | google.golang.org/grpc (indirect) | v1.67.1 | v1.85.0 |
  | github.com/klauspost/compress (indirect) | v1.16.7 | v1.20.5 |

  Other indirect dependencies were updated within their major version. `github.com/containerd/containerd`, `github.com/docker/docker` and `oras.land/oras-go` v1 are no longer in the module graph.
- HorizontalPodAutoscaler handling moved from the removed `autoscaling/v2beta2` API to `autoscaling/v2` (same schema; `v2beta2` is no longer served by Kubernetes 1.26+ and was dropped from client-go).
- VPA update mode `"Auto"` is now applied as `Recreate`, since upstream deprecated `Auto` and documents it as equivalent to `Recreate`.
- `.golangci.yml` converted to a valid golangci-lint v2 schema. The file declared `version: "2"` but used v1 keys. The enabled and disabled linter set is unchanged: the former `gosimple` checks now run as `staticcheck` `S1*`.

### Security

- `govulncheck` reachable vulnerabilities dropped from 90 to 1. The remaining one is GO-2025-3764 in `github.com/go-pg/pg/v9`, which has no fixed version.

### Deferred

- Major-version upgrades are out of scope for this release: `helm.sh/helm/v4`, `cloud.google.com/go/pubsub/v2` (v1 is marked deprecated upstream), `github.com/kubernetes-csi/external-snapshotter/client/v8` (currently v6) and `github.com/go-pg/pg/v10` (currently v9).

## [1.0.0] - 2026-03-30

### Added

- Initial open-source release of 01cloud-core.
- Queue-driven worker for Kubernetes and Helm operations.
- Public project documentation, contribution guide, security policy, and community standards.
