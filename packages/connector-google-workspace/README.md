# @baori/connector-google-workspace

The Google Workspace connector for Baori: Gmail and Google Calendar, each call on the token of the end user the run acts for. It is data: the `baori` block of package.json declares the hosts, the env key names, the scopes, the sign-in and each tool; openapi.json describes the operations; fake.js answers every tool on fakes, from each person's own mailbox and calendar. It holds no call code and never reads a key.

## Install

`npm install @baori/connector-google-workspace`, then name a connection with `driver: 'google-workspace'` in config/connections.ts, reading `clientId` and `clientSecret` with `env('GOOGLE_WORKSPACE_CLIENT_ID')` and `env('GOOGLE_WORKSPACE_CLIENT_SECRET')`. These are the package's own keys, not the Drive connector's, so the Gmail review of this client never covers Drive; set the same values in both if you want one Google client.

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  workspace: {
    driver: 'google-workspace',
    clientId: env('GOOGLE_WORKSPACE_CLIENT_ID'),
    clientSecret: env('GOOGLE_WORKSPACE_CLIENT_SECRET'),
  },
})
```

## Tools

| Tool              | Access | Scope           | What it does                                                                                                                                                                                       |
| ----------------- | ------ | --------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `search-messages` | read   | gmail.readonly  | Finds messages in the person's inbox by sender, one subject word and the days after and before. The guard writes the Gmail query `in:inbox from:... subject:... after:... before:...`.            |
| `read-message`    | read   | gmail.readonly  | Reads one message: From, To, Cc, Subject and Date, and its text/plain part, quoted-printable or base64 decoded, multipart walked, at most 100,000 bytes, with `truncated` set when cut.             |
| `send-message`    | write  | gmail.send      | Sends one plain text message from the person's own address. The guard writes the RFC 5322 message from `to`, `cc`, `subject` and `body` and sends it base64url in `raw`.                        |
| `list-events`     | read   | calendar.events | Lists the person's events on their primary calendar, single events in start order.                                                                                                                |
| `create-event`    | write  | calendar.events | Makes one event on the person's primary calendar and invites every guest (`sendUpdates=all`); the approval shows "an invitation goes to every guest".                                              |

No tool takes raw message text or Gmail query syntax: the search takes plain fields and the guard writes the query; send-message takes structured fields, a line break in any header value is refused before the approval binds, and the approval and the tool hash bind those fields, never the bytes sent. From is the signed-in account's own address, read from `GET /gmail/v1/users/me/profile` just before the send. The Message-ID is made from the operation id.

send-message has no idempotency key, so a send whose answer is lost is reported unknown, parked for a person, and never sent again. create-event sends the operation id, kept to Google's lowercase a to v and digits, as the event id: a repeat of the same operation answered 409 duplicate is read as the event already made. Google warns that it "cannot guarantee that ID collisions will be detected at event creation time", so a collision with an event made outside Baori may go unnoticed.

Reads retry Google's rate limits (403 `rateLimitExceeded` or `userRateLimitExceeded`, and 429) with exponential backoff; send-message is never retried. There are no Gmail labels or drafts, no calendar edit or delete, and no attachments.

## Sign-in

Each end user signs in through the hosted sign-in with their own Google account: authorize at `https://accounts.google.com/o/oauth2/v2/auth` with `access_type=offline` and PKCE S256, token at `https://oauth2.googleapis.com/token`, revoke by POST at `https://oauth2.googleapis.com/revoke` with the refresh token form-urlencoded. The scopes are `gmail.readonly`, `gmail.send` and `calendar.events`, and nothing broader. Google lets a person approve only some of them; a sign-in that grants fewer is refused whole and asks the person to approve every permission. A refresh refused with `invalid_grant` marks only that person's connection as needing sign-in. Google ends a refresh token unused for 6 months, on a password change while it holds Gmail scopes, after 7 days while the app is in Testing, and drops the oldest when a person passes 100 tokens for one client.

`gmail.readonly` is a Google **restricted** scope and `gmail.send` a sensitive one. Until the Google app passes Google's restricted-scope security assessment, Gmail reading works only for the named test users of the app, whose sign-in lapses every 7 days. `send-message` also needs `gmail.readonly` to read the account's own address for From.

## Webhook

None. Gmail push goes through Cloud Pub/Sub, authenticated by a Pub/Sub JWT, and Calendar watch channels carry only an app-set channel token; neither is an HMAC signature, and neither ships in this package.

## Vendor facts and sources, checked on 15 November 2026

- Gmail hosts and paths (gmail.googleapis.com, `gmail/v1/users/{userId}/...`): https://gmail.googleapis.com/$discovery/rest?version=v1
- Calendar host and path (www.googleapis.com, `calendar/v3/`): https://www.googleapis.com/discovery/v1/apis/calendar/v3/rest
- messages.list and its `q`: https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages/list
- messages.get and `format=raw`: https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages/get and https://developers.google.com/workspace/gmail/api/reference/rest/v1/Format
- messages.send, `raw` base64url RFC 2822: https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages/send and https://developers.google.com/workspace/gmail/api/guides/sending
- getProfile and its `emailAddress`, readable with gmail.readonly: https://developers.google.com/workspace/gmail/api/reference/rest/v1/users/getProfile
- events.list and events.insert, `sendUpdates`: https://developers.google.com/workspace/calendar/api/v3/reference/events/list and https://developers.google.com/workspace/calendar/api/v3/reference/events/insert
- Client-supplied event id (base32hex, 5 to 1024 characters, collisions): https://developers.google.com/workspace/calendar/api/v3/reference/events
- 409 duplicate: https://developers.google.com/workspace/calendar/api/guides/errors
- Gmail scopes, restricted and sensitive: https://developers.google.com/workspace/gmail/api/auth/scopes
- OAuth for web server apps, offline access, granular consent, revoke: https://developers.google.com/identity/protocols/oauth2/web-server
- PKCE S256: https://developers.google.com/identity/protocols/oauth2/native-app
- Refresh token expiry: https://developers.google.com/identity/protocols/oauth2
- Rate limits and backoff: https://developers.google.com/workspace/gmail/api/guides/handle-errors and https://developers.google.com/workspace/calendar/api/guides/errors
- Gmail push through Pub/Sub: https://developers.google.com/workspace/gmail/api/guides/push and https://docs.cloud.google.com/pubsub/docs/authenticate-push-subscriptions
- Calendar watch channels: https://developers.google.com/workspace/calendar/api/guides/push

## Smoke test

Run `test/connector-google-workspace-smoke.test.ts` from the repository with `BAORI_LIVE_SMOKE=1`, `GOOGLE_WORKSPACE_SMOKE_CLIENT_ID`, `GOOGLE_WORKSPACE_SMOKE_CLIENT_SECRET` and `GOOGLE_WORKSPACE_SMOKE_REFRESH_TOKEN` set, the last for a test user of the app. It renews the sign-in and searches the inbox. It sends nothing unless `GOOGLE_WORKSPACE_SMOKE_WRITE=1` and `GOOGLE_WORKSPACE_SMOKE_TO` are set as well; only then does it send one message to that address. It never revokes the sign-in.

## Check it

Run `npm test`. It runs the Baori connector suite on this folder.
