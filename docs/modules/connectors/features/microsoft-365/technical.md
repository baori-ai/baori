# Microsoft 365: how it works

- **The package.** `packages/connector-microsoft-365` is data only: the `baori` block declares driver `microsoft-365`, env `MICROSOFT_365_CLIENT_ID` and `MICROSOFT_365_CLIENT_SECRET`, the hosts `graph.microsoft.com` and `login.microsoftonline.com` (the token host the fence must let the sign-in reach), a person sign-in with `endUser: true`, and five tools over Microsoft Graph v1.0.
- **Path.** HTTP, not MCP. Microsoft's Outlook Mail and Calendar MCP servers are a preview of Agent 365 and Copilot Studio that needs Agent 365 licences or Copilot Credits, and Microsoft keeps them only for backward compatibility. See [decisions during build](../../../../decisions-during-build.md).
- **Sign-in.** Authorize at `https://login.microsoftonline.com/common/oauth2/v2.0/authorize` with PKCE S256; token at `https://login.microsoftonline.com/common/oauth2/v2.0/token`. `common` takes work or school and personal accounts. The scopes are `offline_access`, `Mail.Read`, `Mail.Send`, `Calendars.Read` and `Calendars.ReadWrite`. `grantedScope: entra` reads the token answer's scope field in any case, URL-decoded, without the `https://graph.microsoft.com/` address, and with `offline_access` granted along with any delegated permission; a grant with fewer scopes refuses the sign-in. No revoke address.
- **Search.** The guard composes Graph's `$search` as one quoted KQL value from `received>`, `received<`, `from:` and `subject:` terms of plain typed fields, escaping a quote or backslash; no input takes query syntax. With no field, no `$search` is sent.
- **Mail.** `send-message` posts `{ message }` to `/v1.0/me/sendMail` with a `Text` body only; Graph answers 202 with no body, which the executor reads as an empty output. It takes no idempotency key, so a lost answer is unknown and parks for a person.
- **Events.** `create-event` sends the operation id as the event's `transactionId`; Graph sends invitations to every attendee.
- **Rate limits.** A 429 carries `Retry-After` in seconds; a read waits as told and retries a bounded number of times, a write is not retried.
- **Proofs.** `packages/connector-microsoft-365/test`, `packages/baori/test/microsoft-365-tools.test.ts`, `runtime/internal/connector/microsoft365_live_test.go`, `runtime/internal/signin/entra_test.go`, `test/connector-microsoft-365-acceptance.test.ts` and the opt-in `test/connector-microsoft-365-smoke.test.ts`.

## Vendor facts

Checked on Microsoft's own pages on 17 November 2026.

| Fact                                                                                                                      | Source                                                                                                        |
| ------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| The Mail MCP server is a preview on `agent365.svc.cloud.microsoft`, kept for backward compatibility only                  | [Mail reference](https://learn.microsoft.com/en-us/microsoft-agent-365/mcp-server-reference/mail)             |
| Agent 365 needs a qualifying per-user licence                                                                             | [Agent 365 overview](https://learn.microsoft.com/en-us/microsoft-agent-365/overview)                          |
| Work IQ MCP uses Copilot Credits                                                                                          | [Work IQ](https://learn.microsoft.com/en-us/microsoft-copilot-studio/use-work-iq)                             |
| `{tenant}` takes `common`, `organizations`, `consumers` or an id; PKCE; the token answer's `scope` example is URL-encoded | [Authorization code flow](https://learn.microsoft.com/en-us/entra/identity-platform/v2-oauth2-auth-code-flow) |
| `offline_access` gives a refresh token and is implicitly granted with any delegated permission                            | [OpenID Connect scopes](https://learn.microsoft.com/en-us/entra/identity-platform/scopes-oidc)                |
| `$search` on messages takes KQL inside double quotes, sorted by the date sent                                             | [$search](https://learn.microsoft.com/en-us/graph/search-query-parameter)                                     |
| On v1.0 the `$` prefix is optional for only some APIs                                                                     | [Query parameters](https://learn.microsoft.com/en-us/graph/query-parameters)                                  |
| A message list's default page is 10                                                                                       | [List messages](https://learn.microsoft.com/en-us/graph/api/user-list-messages?view=graph-rest-1.0)           |
| Get message needs `Mail.ReadBasic` or `Mail.Read`                                                                         | [Get message](https://learn.microsoft.com/en-us/graph/api/message-get?view=graph-rest-1.0)                    |
| sendMail needs `Mail.Send` and answers 202 with no body                                                                   | [sendMail](https://learn.microsoft.com/en-us/graph/api/user-sendmail?view=graph-rest-1.0)                     |
| calendarView takes `startDateTime` and `endDateTime`; `Calendars.ReadBasic` or `Calendars.Read`                           | [calendarView](https://learn.microsoft.com/en-us/graph/api/user-list-calendarview?view=graph-rest-1.0)        |
| Create event needs `Calendars.ReadWrite`                                                                                  | [Create event](https://learn.microsoft.com/en-us/graph/api/user-post-events?view=graph-rest-1.0)              |
| `transactionId` avoids redundant creates on client retries                                                                | [event](https://learn.microsoft.com/en-us/graph/api/resources/event?view=graph-rest-1.0)                      |
| 429 with `Retry-After`                                                                                                    | [Throttling](https://learn.microsoft.com/en-us/graph/throttling)                                              |
| Outlook: 10,000 requests in 10 minutes and four concurrent per app and mailbox                                            | [Service limits](https://learn.microsoft.com/en-us/graph/throttling-limits)                                   |
| Notifications: `validationToken` echo and `clientState`, no signature                                                     | [Webhook delivery](https://learn.microsoft.com/en-us/graph/change-notifications-delivery-webhooks)            |

Unconfirmed on a live tenant: whether the token answer lists both calendar scopes, whether `received>` takes `YYYY-MM-DD`, whether Graph reads `%24search` as `$search`, and what a repeated `transactionId` answers.
