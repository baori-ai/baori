# Journey: an owner signs in to the runtime console from Egret

Actor: a person who holds an account on Egret and a permission on one environment of one company.

| Step | Where                | What happens                                                                                                                                | Guarded by                                                          |
| ---- | -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------- |
| 1    | Egret                | the person opens the runtime console from Egret, in the framed pane or a full page                                                          | `runtime/internal/callers/egret/issuer_test.go`                     |
| 2    | the runtime          | the runtime exchanges the code with Egret itself, as a named issuer                                                                         | `runtime/internal/callers/egret/issuer_test.go`                     |
| 3    | the runtime          | it checks the identity statement for its environment, company and permission snapshot, the nonce once, and refuses a replay                 | `runtime/internal/callers/egret/refusals_test.go`, `attack_test.go` |
| 4    | the console          | a durable session starts, 60 minutes idle and 8 hours at most, and each request re-checks the live permission                               | `runtime/internal/callers/egret/support_test.go`                    |
| 5    | the pane or the page | the pane talks to Egret's shell by postMessage with no credential and no business content, and falls back to the full page when unreachable | `packages/view/test/pane-bridge.test.ts`                            |

The journey ends with the person in the console. A guarded action from here goes through the step-up journey.
