# Journey: a server is enrolled with Egret through the connector

Actor: the owner of a server on the "Use my own server" path.

| Step | Where         | What happens                                                                                                         | Guarded by                                                                                                                                  |
| ---- | ------------- | -------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| 1    | the server    | the connector runs beside the runtime image through the `connector` profile in `docker/compose.yaml`                 | `runtime/cmd/connector/connector_compose_test.go`                                                                                           |
| 2    | the server    | enrolment makes the key pair on the server and sends the public key with a single-use code                           | `runtime/internal/egret/enrol_test.go`                                                                                                      |
| 3    | the owner     | the owner confirms the two fingerprints, the server key and Egret's pinned document key, before any document applies | `runtime/internal/egret/enrol_test.go`                                                                                                      |
| 4    | the connector | each sync applies a signed, newer desired state with a cosign-verified image and reports counts in observed state    | `TestComposeConnectorEnrolsSyncsAndDrivesARun`                                                                                              |
| 5    | the connector | a wrong signature, an older document, an action off the list or a replay is refused, counted and changes nothing     | `TestComposeRefusesWrongSignature`, `TestComposeRefusesOlderDocument`, `TestComposeRefusesActionOffList`, `TestComposeReplayChangesNothing` |

The journey ends when a run started through `POST /api/runs` completes and the next observed state counts it.
