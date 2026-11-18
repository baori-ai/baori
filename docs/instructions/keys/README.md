# Keys

A key is how a caller proves it may use a way in. Baori keeps only a SHA-256 hash of each key in `.baori/keys.json` (mode 0600, ignored by git); the key itself is printed once and never stored, logged or shown again.

## Making a key

```sh
baori key:create support-desk --can refund:run,support:* --expires 30d
```

A permission is `<agent>:run`, `<group>:*` or `operator`. A route in group `support` accepts a key holding `support:*` or the agent's own `refund:run`. `operator` passes every `/api/` route in either mode and starts every agent with an http or mcp route, so the view can point at a live guard with it; it never opens a route and never starts a scheduled-only agent on demand. A bare `*`, an unknown form, a taken name, `DEV_KEY` and an expiry that is not a whole number of days refuse with a sentence and change nothing.

Key creation has no network path: it writes the local file, which a running guard rereads on its next call.

## Listing and revoking

`baori key:list` shows names, permissions and expiry, never a key or a hash, and `DEV_KEY` as fakes mode only. `baori key:list --json` prints the same as JSON.

`baori key:revoke support-desk` removes the key; the guard refuses it from its next call. A run it started before finishes, with its actor kept.

## Routes that need no key

`/webhooks/` and `/tickets/` sit outside the `/api/` key check. A ticket address is itself the secret: the guard signs it, never logs it, and answers a bare `404` to a token that does not open. Ticket answers are limited to 60 a minute per caller address, counted before the token is read, and read up to 1 MiB.

## The dev key

`DEV_KEY` is built in and public on purpose. A guard in fakes mode accepts it from any machine that can reach it; a guard in live mode refuses it. `baori dev` says it is in use and its printed commands carry it, and Play in the view sends it, so runs it starts show the actor dev key. A call with no key at all is still refused.

On a live guard the view asks once for a key, holds it for the tab only (never `localStorage`, a cookie or the URL), and asks again after a refusal.

Tests make their keys at test time and docs use plainly fake values such as `bk_fake`, so no committed file holds a key-shaped secret.
