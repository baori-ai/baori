# Journey: a guarded action asks for a fresh confirmation

Actor: a person signed in to the runtime console, or an operator key from the CLI.

| Step | Where       | What happens                                                                                                                                                     | Guarded by                                       |
| ---- | ----------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------ |
| 1    | the console | the person starts an always-asked action: secrets, production changes, deletes, approver changes, cloud account links, or show, erase or correct a person's data | `runtime/internal/callers/stepup/guards_test.go` |
| 2    | the runtime | the runtime holds the action and issues a challenge bound to that one action and its exact body, stored in the run database                                      | `runtime/internal/callers/stepup/stepup_test.go` |
| 3    | Egret       | the console opens the prompt in a new window; the person confirms with a passkey first; the window reports the challenge id back by postMessage                  | `runtime/internal/callers/stepup/rig_test.go`    |
| 4    | the runtime | any replica redeems the challenge once and resumes the action; a confirmation for one action never answers another, a high-risk answer included                  | `runtime/internal/callers/stepup/stepup_test.go` |
| 5    | the audit   | an operator key needs no step-up but every always-asked kind it performs is audited by the key name (D-01M7YXBQK4QNGF8M8VCRBFJ899)                               | `runtime/internal/callers/stepup/guards_test.go` |
