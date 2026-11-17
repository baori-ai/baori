# GitHub: technical

Package: [packages/connector-github](../../../../../packages/connector-github/README.md), data only. Vendor facts with their sources, checked on 15 November 2026, are in the package README; the ones the code rests on:

- REST at `https://api.github.com` with `Accept: application/vnd.github+json`, `X-GitHub-Api-Version: 2026-03-10` and a User-Agent, held once as the package's fixed headers (https://docs.github.com/en/rest/about-the-rest-api/api-versions).
- OAuth app sign-in, PKCE S256 only; the token answer lists scopes comma-separated, `"scope":"repo,gist"`; expiring user tokens last 8 hours with a 6 month refresh token that rotates (https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/authorizing-oauth-apps).
- Grant revoke `DELETE /applications/{client_id}/grant`, basic auth and `access_token` in the body (https://docs.github.com/en/rest/apps/oauth-applications).
- Rate limits: 403 or 429; `retry-after`, else `x-ratelimit-reset` when `x-ratelimit-remaining` is 0, else at least a minute (https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api).
- `X-Hub-Signature-256` over the raw body, constant-time compare, the documented vector (https://docs.github.com/en/webhooks/using-webhooks/validating-webhook-deliveries); redelivery keeps `X-GitHub-Delivery` within 3 days (https://docs.github.com/en/webhooks/using-webhooks/best-practices-for-using-webhooks).

How the guard holds it:

- **Allow list.** The block's `allowList` names the `repositories` setting, the fields `owner` and `repo`, the `repo:` term and the event field `repository.full_name`. The build narrows `owner` and `repo` to the listed parts, puts the listed pairs in the tool's `request.allowed`, which the executor checks before any request (`vendorwire.Allowed`), adds one `repo:` term per listed repository to the composed search (`compose.fixed`), and copies the list into the webhook signing as `listed`.
- **Sign-in.** `grantedScope: comma` reads the granted scopes comma-separated (`signin/pkce.go`); `revokeAuth: client-basic` sends the grant revoke (`signin/withdraw.go`).
- **Rate limit.** `vendorwire.GitHubWait` knows a GitHub answer by `X-GitHub-Request-Id`; a read waits the stated time exactly, a write is not retried.
- **Webhook.** `signing/github.go` verifies; `door/github.go` answers a ping, refuses a delivery with no id, drops an unlisted repository and gives the run `{event, payload}`. The 72 hour repeat window stops a redelivery.

Proofs: `runtime/internal/signing/github_test.go`, `runtime/internal/door/github_test.go`, `runtime/internal/signin/github_test.go`, `runtime/internal/connector/github_live_test.go`, `runtime/internal/engine/github_write_test.go`, `packages/baori/test/github-tools.test.ts`, the package tests, `test/connector-batch-secrets.test.ts` and `test/connector-github-smoke.test.ts`.

## Webhook registration

Read on 17 November 2026 on [https://docs.github.com/en/rest/repos/webhooks](https://docs.github.com/en/rest/repos/webhooks). The REST docs list repository webhooks (GET and POST /repos/{owner}/{repo}/hooks, PATCH /repos/{owner}/{repo}/hooks/{hook_id}). Classic and OAuth app tokens need read:repo_hook or repo to read a hook's configuration and write:repo_hook or repo to update it; fine-grained tokens need the Webhooks repository permission, write to create. This connection signs in as a person, so the guard holds no token of its own to register with; registering through a person's sign-in is filed as follow-up.

The guard does not register it; `baori doctor --console <address>` and `baori connect` print the exact address and events to paste. Add a repository webhook with this payload URL, content type application/json, the connection's signing secret and the events below.
