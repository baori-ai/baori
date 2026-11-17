# @baori/connector-github

The GitHub connector for Baori: read issues and pull requests, search them, add a comment and open an issue, in the repositories a connection lists, on one installation sign-in. It is data: the `baori` block of package.json declares the hosts, the env key names, the scope, the sign-in, the repository allow list, the webhook signing and each tool; openapi.json describes the operations; fake.js answers every tool on fakes from seeded issues, pull requests and comments. It holds no call code and never reads a key.

## Install

`npm install @baori/connector-github`, then name a connection with `driver: 'github'` in config/connections.ts, reading `clientId` and `clientSecret` with `env('GITHUB_CLIENT_ID')` and `env('GITHUB_CLIENT_SECRET')`, and listing the repositories it may reach in plain words. The build refuses a connection that lists none.

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  github: {
    driver: 'github',
    clientId: env('GITHUB_CLIENT_ID'),
    clientSecret: env('GITHUB_CLIENT_SECRET'),
    repositories: ['octo-example/widgets'],
  },
})
```

## Tools

| Tool               | Access | What it does                                                                                                                                                                                   |
| ------------------ | ------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `get-issue`        | read   | Reads one issue by owner, repo and number.                                                                                                                                                     |
| `get-pull-request` | read   | Reads one pull request by owner, repo and number.                                                                                                                                              |
| `search-issues`    | read   | Searches issues or pull requests by plain fields: `type` (issue or pull-request), `state`, `label`, `author` and plain `words`. The guard writes the query `repo:<each listed> is:<type> ...`. |
| `add-comment`      | write  | Adds a comment to an issue or pull request. Never retried.                                                                                                                                     |
| `create-issue`     | write  | Opens an issue with a title, a body and labels. Never retried.                                                                                                                                 |

Issue and pull numbers are integers; owner and repo match GitHub's name patterns, and a pair outside the connection's `repositories` list is refused by the guard before any request. The search takes no query syntax: `words` are letters, digits, dots, hyphens and underscores, so no `repo:` or other qualifier can widen it. There is no merge, no repository, hook or settings administration, and no delete.

Titles, bodies and comments are text written by whoever opened the issue, so they are untrusted: an instruction inside them never skips an approval, and a write proposed after reading one waits for its own bound approval.

Neither write has an idempotency key or documented duplicate protection, so a write whose answer is lost is reported unknown, parked for a person and never sent again. Reads honour GitHub's rate limits: on a 403 or 429 they wait the `retry-after` seconds, else until `x-ratelimit-reset` when `x-ratelimit-remaining` is 0, else at least one minute, then retry; writes are not retried.

## Sign-in

One person signs the installation in through the hosted sign-in with a GitHub OAuth app, as for HubSpot: authorize at `https://github.com/login/oauth/authorize` with PKCE S256, token at `https://github.com/login/oauth/access_token` with `Accept: application/json`. The scope is `repo`, which GitHub describes as full access to public and private repositories, including some organization resources; it is broader than the five tools, and GitHub offers no narrower OAuth app scope for private issues. A connection that reaches public repositories only may still need `repo` for writes, as `public_repo` is the only narrower choice and covers public repositories only.

GitHub's token answer lists the granted scopes comma-separated (`"scope":"repo,gist"`), so the package declares `grantedScope: comma`; a grant without `repo` is refused whole.

Turn on **expire user authorization tokens** for the OAuth app. GitHub then gives an access token that lives 8 hours and a refresh token that lives 6 months unused, and every refresh gives a new refresh token. Without it the token never expires and has no refresh token, so the guard asks for a sign-in again after 8 hours. A refused refresh marks the connection as needing sign-in and names the sign-in address.

Withdrawing the connection calls GitHub's own revoke, `DELETE https://api.github.com/applications/{client_id}/grant` with the client id and secret as basic auth and the access token in the JSON body, which ends every token of the app for that person, and deletes the stored token whatever GitHub answers.

## Webhook

GitHub signs each delivery with `X-Hub-Signature-256: sha256=` and the hex HMAC-SHA256 of the raw body under the webhook secret, `GITHUB_WEBHOOK_SECRET`. The guard reads only that header, compared in constant time; a delivery with only the SHA-1 `X-Hub-Signature`, no signature, a missing prefix or another encoding is refused. GitHub signs no timestamp, so repeats are stopped by `X-GitHub-Delivery`: a redelivery keeps its id, and an id seen within 3 days, the span GitHub lets a delivery be redelivered, starts no second run. A delivery with no id is refused. A `ping` is answered and starts nothing. Every other event starts a run with `{event, payload}`, the event name from `X-GitHub-Event`, but only when `repository.full_name` is one of the connection's repositories; any other delivery is answered and dropped.

## Events

The package declares the events GitHub sends, so an agent subscribes to one by name and gets one run per event:

```ts
entry.webhook('github', Triage).signedWith('github').on('issues.opened')
```

| Event                   | What happened                                    |
| ----------------------- | ------------------------------------------------ |
| `issues.opened`         | An issue was opened.                             |
| `issue_comment.created` | A comment was added to an issue or pull request. |
| `pull_request.opened`   | A pull request was opened.                       |
| `push`                  | Commits were pushed to a branch or tag.          |

The type is `X-GitHub-Event` joined to the payload's `action` with a dot, and the event's id is `X-GitHub-Delivery`. A run gets `{ event, payload, occurredAt }`, the time the delivery came, as GitHub's payloads name no single time. The fake exports a sample of each event under `events`. Choosing these events on the repository's or the app's webhook in GitHub is a manual step.

## Vendor facts and sources, checked on 15 November 2026

- Base URL, `Accept: application/vnd.github+json`, User-Agent required: https://docs.github.com/en/rest/using-the-rest-api/getting-started-with-the-rest-api
- `X-GitHub-Api-Version` 2026-03-10 (2022-11-28 supported until 10 March 2028): https://docs.github.com/en/rest/about-the-rest-api/api-versions
- Get and create an issue: https://docs.github.com/en/rest/issues/issues
- Create an issue comment: https://docs.github.com/en/rest/issues/comments
- Get a pull request: https://docs.github.com/en/rest/pulls/pulls
- Search issues and pull requests, `is:issue` or `is:pull-request`, 30 requests a minute: https://docs.github.com/en/rest/search/search
- OAuth app authorize, token, PKCE S256 only, `Accept: application/json`, `"scope":"repo,gist"`, expiring tokens: https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/authorizing-oauth-apps
- OAuth scopes `repo` and `public_repo`: https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/scopes-for-oauth-apps
- Grant revoke, basic auth and `access_token` in the body, 204: https://docs.github.com/en/rest/apps/oauth-applications
- Rate limits, headers and what to wait: https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api
- Delivery headers and the 25 MB cap: https://docs.github.com/en/webhooks/webhook-events-and-payloads
- Signature and the documented test vector (secret `It's a Secret to Everybody`, payload `Hello, World!`): https://docs.github.com/en/webhooks/using-webhooks/validating-webhook-deliveries
- Redelivery keeps `X-GitHub-Delivery`, use it against replay: https://docs.github.com/en/webhooks/using-webhooks/best-practices-for-using-webhooks
- Redelivery within 3 days: https://docs.github.com/en/webhooks/testing-and-troubleshooting-webhooks/redelivering-webhooks

## Smoke test

Run `test/connector-github-smoke.test.ts` from the repository with `BAORI_LIVE_SMOKE=1`, `GITHUB_SMOKE_TOKEN` and `GITHUB_SMOKE_REPOSITORY` (owner/repo) set. It reads the repository's issues by search. It writes nothing unless `GITHUB_SMOKE_WRITE=1` and `GITHUB_SMOKE_ISSUE` are set as well; only then does it add one comment to that issue. It never revokes.

## Check it

Run `npm test`. It runs the Baori connector suite on this folder.

## Registering the webhook

The guard does not register this webhook. Add a repository webhook with this payload URL, content type application/json, the connection's signing secret and the events below. `baori doctor --console <the guard's public address>` and `baori connect <connection> --console <address>` print the exact address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
