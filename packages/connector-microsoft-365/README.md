# @baori/connector-microsoft-365

The Microsoft 365 connector for Baori: Outlook mail and the Outlook calendar over Microsoft Graph v1.0, each call on the token of the end user the run acts for. It is data: the `baori` block of package.json declares the hosts, the env key names, the scopes, the sign-in and each tool; openapi.json describes the operations; fake.js answers every tool on fakes, from each person's own mailbox and calendar. It holds no call code and never reads a key.

## Install

`npm install @baori/connector-microsoft-365`, then name a connection with `driver: 'microsoft-365'` in config/connections.ts, reading `clientId` and `clientSecret` with `env('MICROSOFT_365_CLIENT_ID')` and `env('MICROSOFT_365_CLIENT_SECRET')`. These are the package's own keys from its own app registration. It never reads the Teams approval bot's `TEAMS_APP_ID`, `TEAMS_APP_PASSWORD` or `TEAMS_TENANT_ID`, and the SharePoint connection's client credentials stay its own.

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  outlook: {
    driver: 'microsoft-365',
    clientId: env('MICROSOFT_365_CLIENT_ID'),
    clientSecret: env('MICROSOFT_365_CLIENT_SECRET'),
  },
})
```

## Path taken

Microsoft Graph v1.0 over HTTP at `graph.microsoft.com`, not an MCP server. Microsoft's Outlook Mail and Calendar MCP servers (`mcp_MailTools`, `mcp_CalendarTools`) are a preview of Microsoft Agent 365 and Copilot Studio, reached at `agent365.svc.cloud.microsoft` per tenant. Agent 365 needs a qualifying per-user Agent 365 licence, Work IQ MCP bills Copilot Credits, and Microsoft says the application-specific Microsoft 365 MCP tools are kept only for backward compatibility and are not for production or new projects. A normal delegated token of a person without those licences does not reach them.

## Tools

| Tool              | Access | Scope               | What it does                                                                                                                                                                                |
| ----------------- | ------ | ------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `search-messages` | read   | Mail.Read           | Finds messages in the person's Inbox by sender, one subject word and the days after and before. The guard writes the quoted KQL `$search="received>... received<... from:... subject:..."`. |
| `read-message`    | read   | Mail.Read           | Reads one message: sender, recipients, subject, received time and its body as Outlook keeps it, HTML or text.                                                                               |
| `send-message`    | write  | Mail.Send           | Sends one plain text message from the person's own mailbox with `POST /me/sendMail`; Outlook answers 202 with no body and keeps a copy in Sent Items.                                       |
| `list-events`     | read   | Calendars.Read      | Lists the events of the person's default calendar between two times with `calendarView`, each repeat as its own event.                                                                      |
| `create-event`    | write  | Calendars.ReadWrite | Makes one event on the person's default calendar with `POST /me/events`; Outlook sends an invitation to every attendee.                                                                     |

No tool takes raw query syntax: the search takes plain fields and the guard writes the `$search` value, each term inside one pair of double quotes, a double quote or backslash escaped. The `$` options other than `$search` (`$top`, `$select`, `$orderby`) are not sent, so each list answers Graph's default page of 10. Graph sorts a `$search` answer by the date sent; with no field given the guard sends no `$search` and the Inbox is listed in Graph's default order.

`Mail.ReadBasic` and `Calendars.ReadBasic` are narrower, but they leave out the message body and the event's attendees and body, which these tools return, so the read tools take `Mail.Read` and `Calendars.Read`. `Mail.Send` and `Calendars.ReadWrite` are the least privileged permissions for sending and making an event.

send-message has no idempotency key, so a send whose answer is lost is reported unknown, parked for a person, and never sent again. create-event sends the operation id as the event's `transactionId`, which Microsoft describes as "a custom identifier specified by a client app for the server to avoid redundant POST operations in case of client retries to create the same event". What Graph answers to a repeat with the same `transactionId` is not documented, so no duplicate status is declared.

Graph answers a throttled call `429 Too Many Requests` with `Retry-After` in seconds. Reads wait as told and retry a bounded number of times; send-message is never retried. Outlook allows 10,000 requests in 10 minutes and four concurrent requests for each app and mailbox. There are no folders other than the Inbox, no drafts, no attachments and no calendar edit or delete.

## Sign-in

Each end user signs in through the hosted sign-in with their own Microsoft account: authorize at `https://login.microsoftonline.com/common/oauth2/v2.0/authorize` with PKCE S256, token at `https://login.microsoftonline.com/common/oauth2/v2.0/token`. `common` lets both work or school accounts and personal Microsoft accounts sign in, as the Google Workspace connector takes any Google account; the app registration must allow both account types. A single-tenant registration needs its own tenant in place of `common`, which this package does not offer. The scopes are `offline_access`, `Mail.Read`, `Mail.Send`, `Calendars.Read` and `Calendars.ReadWrite`, delegated, and nothing broader; Microsoft reads a scope with no resource address as a Microsoft Graph scope. `offline_access` is what makes the token answer carry a refresh token.

The token answer's `scope` field is read with `grantedScope: entra`: Microsoft's own example writes it URL-encoded and lowercase with the resource address (`https%3A%2F%2Fgraph.microsoft.com%2Fmail.read`), so each granted scope is compared without case and without its resource address, and `offline_access` counts as granted with any delegated permission, as Microsoft states. A sign-in that grants fewer of the declared scopes is refused whole. Microsoft may hand back a new refresh token on each renewal and says to discard the old one; the guard keeps the newest.

Microsoft documents no RFC 7009 revoke address for the identity platform, so the package names none; a withdrawn sign-in is forgotten by the guard, and the person removes the app's consent at myapps.microsoft.com or their account page.

## Webhook

None. Graph change notifications are not signed: a subscription is checked once with a `validationToken` the endpoint must echo, and each notification carries the `clientState` the subscriber chose, compared for equality; rich notifications are encrypted with the subscriber's certificate. No signing scheme of the guard checks a `clientState`, the `validationToken` echo is a handshake the door does not answer, and making and renewing subscriptions is out of scope, so, as with Gmail push and Calendar watch channels in the Google Workspace connector, no webhook ships.

## Vendor facts and sources, checked on 17 November 2026

- Mail MCP server, preview, Agent 365 host, backward compatibility only: https://learn.microsoft.com/en-us/microsoft-agent-365/mcp-server-reference/mail
- Agent 365 licensing: https://learn.microsoft.com/en-us/microsoft-agent-365/overview
- Work IQ MCP and Copilot Credits: https://learn.microsoft.com/en-us/microsoft-copilot-studio/use-work-iq
- Authorization code flow, `{tenant}` values `common`, `organizations`, `consumers`, PKCE, the token answer and refresh: https://learn.microsoft.com/en-us/entra/identity-platform/v2-oauth2-auth-code-flow
- `offline_access` and the OpenID Connect scopes: https://learn.microsoft.com/en-us/entra/identity-platform/scopes-oidc
- `$search` on messages, KQL properties, double quotes and escaping, sorted by the date sent: https://learn.microsoft.com/en-us/graph/search-query-parameter
- The `$` prefix and system query options: https://learn.microsoft.com/en-us/graph/query-parameters
- List messages, default page of 10: https://learn.microsoft.com/en-us/graph/api/user-list-messages?view=graph-rest-1.0
- Get message, `Mail.ReadBasic` and `Mail.Read`: https://learn.microsoft.com/en-us/graph/api/message-get?view=graph-rest-1.0
- sendMail, `Mail.Send`, 202 with no body: https://learn.microsoft.com/en-us/graph/api/user-sendmail?view=graph-rest-1.0
- calendarView, `startDateTime` and `endDateTime`, `Calendars.ReadBasic` and `Calendars.Read`: https://learn.microsoft.com/en-us/graph/api/user-list-calendarview?view=graph-rest-1.0
- Create event, `Calendars.ReadWrite`: https://learn.microsoft.com/en-us/graph/api/user-post-events?view=graph-rest-1.0
- Event `transactionId`: https://learn.microsoft.com/en-us/graph/api/resources/event?view=graph-rest-1.0
- Throttling and `Retry-After`: https://learn.microsoft.com/en-us/graph/throttling
- Outlook service limits: https://learn.microsoft.com/en-us/graph/throttling-limits
- Change notifications, `validationToken` and `clientState`: https://learn.microsoft.com/en-us/graph/change-notifications-delivery-webhooks

Not confirmed on a live tenant: that the token answer lists `Calendars.Read` and `Calendars.ReadWrite` both when both are granted; that KQL `received>` and `received<` take a `YYYY-MM-DD` day inside `$search`; that Graph reads `%24search` as `$search`; and what a repeated `transactionId` answers.

## Smoke test

Run `test/connector-microsoft-365-smoke.test.ts` from the repository with `BAORI_LIVE_SMOKE=1`, `MICROSOFT_365_SMOKE_CLIENT_ID`, `MICROSOFT_365_SMOKE_CLIENT_SECRET` and `MICROSOFT_365_SMOKE_REFRESH_TOKEN` set. It renews the sign-in and searches the Inbox. It sends nothing unless `MICROSOFT_365_SMOKE_WRITE=1` and `MICROSOFT_365_SMOKE_TO` are set as well; only then does it send one message to that address.

## Check it

Run `npm test`. It runs the Baori connector suite on this folder.
