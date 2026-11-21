# Journey: an approver answers from an email

Actor: a person eligible to answer one approval, reading the email in any mail app or iPhone Safari.

| Step | Where            | What happens                                                                                                                          | Guarded by                                         |
| ---- | ---------------- | ------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------- |
| 1    | the mailbox      | the runtime sends the email through the customer's mail connection; it carries no business details by default                         | `runtime/internal/mailconfirm/mailconfirm_test.go` |
| 2    | the confirm page | opening the sealed, single-use, expiring link only shows the page; nothing is answered on GET or HEAD                                 | `runtime/internal/mailconfirm/page_test.go`        |
| 3    | the confirm page | one POST with approve or reject spends the link and records the answer; a second submit records nothing and shows the existing answer | `runtime/internal/mailconfirm/mailconfirm_test.go` |
| 4    | the confirm page | an answered, used, expired or wrong-person link shows its own state                                                                   | `runtime/internal/mailconfirm/edges_test.go`       |
| 5    | the full page    | a high-risk answer goes to the full page and its step-up confirmation bound to the approval and the answer; only then is it recorded  | `runtime/internal/mailconfirm/mailconfirm_test.go` |

The page sends no-store, no-referrer, noindex and DENY framing headers and runs no script.
