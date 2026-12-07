# Data Model: 001-go-upgrade-e2e

## TestEnv (test/e2e)
| Field | Type | Notes |
|---|---|---|
| RunID | string | random 6 chars, used in all resource names |
| ClusterName | string | `01cc-e2e-<RunID>` |
| KubeconfigPath | string | temp file from `kind get kubeconfig` |
| Kube | *kubernetes.Clientset | for assertions |
| RabbitURL | string | `amqp://guest:guest@127.0.0.1:<port>/` |
| WS | *WSRecorder | fake API server; `Messages(room) []map[string]any` |
| Worker | *exec.Cmd | built binary, log captured to `<tmp>/worker.log` |
| ChartDir | string | dir holding `e2e-app-<ver>.tgz` |

Lifecycle: `Up()` → scenarios → `Down()` (always, unless `E2E_KEEP=1`).

## Scenario
| Field | Notes |
|---|---|
| Queue | constant from `utils/constants` |
| Payload | `model.Environment` built by `payloads.go` |
| Expect | `func(ctx, *TestEnv) error` polled with `wait.PollUntilContextTimeout` |
| Timeout | default 3m |

## DependencyUpgradeRecord (CHANGELOG / research.md)
module, from, to, or skipped + reason.
