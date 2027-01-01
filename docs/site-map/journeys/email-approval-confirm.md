# Journey: an approver answers from an email

Actor: a person eligible to answer one approval, reading the email in any mail app or iPhone Safari.

| Step | Where            | What happens                                                                                                                          | Guarded by                                             |
| ---- | ---------------- | ------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------ |
| 1    | the mailbox      | the runtime sends the email through the customer's mail connection; it carries no business details by default                         | `runtime/internal/mailconfirm/send_and_answer_test.go` |
| 2    | the confirm page | opening the sealed, single-use, expiring link only shows the page; nothing is answered on GET or HEAD                                 | `runtime/internal/mailconfirm/page_test.go`            |
| 3    | the confirm page | one POST with approve or reject spends the link and records the answer; a second submit records nothing and shows the existing answer | `runtime/internal/mailconfirm/mailconfirm_test.go`     |
| 4    | the confirm page | an answered, used, expired or wrong-person link shows its own state                                                                   | `runtime/internal/mailconfirm/edges_test.go`           |
| 5    | the full page    | a high-risk answer goes to the full page and its step-up confirmation bound to the approval and the answer; only then is it recorded  | `runtime/internal/mailconfirm/mailconfirm_test.go`     |

The page sends no-store, no-referrer, noindex and DENY framing headers and runs no script.

## Exits played on fakes for an email the Meeting Follow-up agent asks to send

These exits are played through `baori dev` on fakes, with the email card answered on Teams.

| Exit                          | What happens                                                                                                                                  | Guarded by                                   |
| ----------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------- |
| F4: a change outside the rule | a change to the recipients is refused with `Message.toRecipients: This field cannot be changed here.`; nothing is sent and the card waits     | `test/meeting-follow-up-faults.test.ts`      |
| F5: not an approver           | a press by a Teams user who is not an approver is refused in that person's own reply only; nothing is recorded and the card waits             | `test/meeting-follow-up-faults.test.ts`      |
| F8: the answer is lost        | the send's answer never comes back, so the write is unknown and the run is parked for a person to say whether it happened; it is never resent | `test/meeting-follow-up-lost-answer.test.ts` |
| F9: the sign-in is withdrawn  | the run stops at the first Outlook step with no card and nothing sent; the person signs in again and a new run is started                     | `test/meeting-follow-up-signin.test.ts`      |
