# Contract: Queue messages exercised by the E2E suite

Transport: RabbitMQ default exchange, routing key = queue name, non-durable queue, JSON body.
Body schema: `model.Environment` (see `model/model.go`, unmarshalled by `utils.GetEnv`).
The exact field set is taken from `model/model.go` at implementation time; the fields below are the
minimum the handlers read and MUST be populated by `test/e2e/payloads.go`.

| Queue (constant) | Handler | Required fields | Observable result |
|---|---|---|---|
| `create-release` (`CreateRelease`) | `connection.CreateRelease` | `ID`, `Application.Cluster.ConfigPath`, `Application.Plugin.Name`, `PluginVersion.Url`, `PluginVersion.Version`, namespace-deriving fields used by `utils.GetNamespace`, values | Namespace exists; Helm release secret `sh.helm.release.v1.<name>.v1`; Deployment Ready |
| `upgrade-release` (`UpgradeRelease`) | `connection.UpgradeRelease` | as above + changed values (e.g. replicas/image tag) | Release revision 2; Deployment reflects new values |
| `list-revision` (`ListRevision`) | `connection.ListRevisions` | as above | Revision list emitted on websocket (≥ 2 entries) |
| `rollback-release` (`RollbackRelease`) | `connection.RollbackRelease` | as above + target revision | Release revision 3 with revision-1 values |
| `active-deactive-environment` (`ActiveDeactiveEnvironment`) | `connection.ActiveDeactiveEnvironment` | as above + active flag | Deployment replicas 0, then restored |
| `destroy-release` (`DestroyRelease`) | `connection.DestroyRelease` | as above | Release secrets gone; namespace deleted/terminating |

Side channels the harness MUST provide:
- WebSocket server at `$API_SERVER/ws-server` accepting `room` + `token` query params.
- `.env` file in the worker's working directory.
