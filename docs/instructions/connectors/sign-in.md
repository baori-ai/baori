# Signing in to a connection

Some connector packages need a person to sign in to the outside tool, such as Google Drive or a calendar, before the guard can call it. The guard runs that sign-in itself: it serves the pages, swaps the code for a token, keeps the token sealed in its store and renews it. The worker, the view, the CLI and the sealed child never see a token. This page says how a person signs in, where the tokens live, how a sign-in ends, how it plays on fakes and what Egret sees.

## Which connections need it

A package declares a `person` sign-in in its `baori` block: the authorize and token addresses, the scopes, optionally a revoke address, how the token is sent and how long it lives. The connection names only the OAuth client in `config/connections.ts`:

```ts
calendar: {
  driver: 'google-workspace',
  clientId: env('GOOGLE_WORKSPACE_CLIENT_ID'),
  clientSecret: env('GOOGLE_WORKSPACE_CLIENT_SECRET'),
},
```

A package whose vendor gives each account its own host, as Zendesk does, declares `siteHost` (such as `.zendesk.com`), leaves `hosts` empty and writes its server and sign-in addresses with `{site}`, such as `https://{site}/oauth/tokens`. The connection names the account's host as `site`: one DNS label of lowercase letters, digits and hyphens followed by the `siteHost` ending. `baori build` refuses any other site, fills `{site}` into the server and the authorize, token and revoke addresses, and declares that one host, so the compiled connection holds plain https addresses and the guard never sees `{site}`.

A token request carries the declared scopes only for a package that opts in with `signIn.tokenScope: true`: the guard then sends them, space-joined, as the `scope` field of the code exchange and of each refresh. Zendesk sets it; Google Drive, Notion and Google Workspace do not, and send what they sent before. A vendor with no RFC 7009 revoke address may declare `revokeMethod: "DELETE"`, and the guard sends the current access token to the revoke address by DELETE instead of posting the refresh token.

A vendor that replaces the refresh token on every renewal declares `signIn.rotatesRefresh: true`. When a renewal of such a sign-in runs out of time, its answer may have spent the old refresh token, so the guard marks the sign-in as needing sign-in again and the call names the sign-in address. Zendesk sets it. For any other sign-in, a renewal that runs out of time refuses the call with a try-again sentence and keeps the sign-in.

A `refreshToken` setting is refused with a sentence that names `baori connect <connection>`. No refresh token is ever read from `.env`.

A package may mark its sign-in as belonging to the end user (`endUser: true`). Then each person who runs the agent signs in once, and a call uses the token of the run's own actor. Without the mark there is one sign-in for the whole installation.

## The redirect address

The guard builds the one address the vendor sends the person back to from its console address, `--console`, which defaults to the guard's own address: `<console>/sign-in/back`. A request's `Host` or forwarded headers never change it, and no return-to address is followed. Register that address with the vendor as the OAuth client's redirect address. `baori doctor` lists it, and flags a sign-in made under an earlier address.

## Signing in, step by step

1. Set the client id and secret in `.env` and run `baori build`.
2. Register the redirect address `baori doctor` lists with the vendor.
3. Start the guard, then run `baori connect <connection>`. For a connection that belongs to the end user, add `--as <person>`, the name of that person's key. It prints the sign-in address first and waits. While the guard runs it holds the store, so `baori connect` asks that guard for the address: give `--url` when the guard is not at `http://127.0.0.1:4317`, and `--key` with an operator key when it runs live. With no guard running it reads the store itself.
4. The person opens the address. The start page names the connection, the tool and what Baori will be able to read, and sends them to the vendor only when they press the button.
5. The person approves at the vendor. The redirect page says they are signed in, and `baori connect` prints a line naming the connection. On a failure it prints the page's own words and nothing changes.

A sign-in address is personal, works once and lives about ten minutes. A run that needs a sign-in it does not have is refused with one sentence that names the connection and gives a fresh address, the same in run output, `baori doctor` and `baori connect`:

```
connection calendar needs ann to sign in before it can be used: open https://guard.example/sign-in/start?link=..., then run it again
```

The address carries no vendor value, OAuth state or secret. After the person signs in, the next run goes through with nothing for the owner to do.

## Custody and refresh

- The guard keeps one row per tenant, connection and person, sealed with a key derived from `BAORI_MEMORY_KEY`. The row's expiry and its needs-sign-in mark are readable without opening the sealed value. No token or PKCE verifier is ever in clear in the store, an event, a log line, a sentence or a page.
- A token is renewed only when it expires within a minute. Two runs that need a renewal at once renew once: a lock in the store lets one renew and the other reuses its token, across guards that share a store.
- A vendor that answers a call with 401 gets one renewal. A read is then sent once more; a write is not sent again and fails with a sentence. A second refusal ends with the sign-in sentence.
- A vendor that refuses the renewal marks the sign-in as needing a new one, and the next call is refused with the sign-in sentence. A vendor that is down or slow refuses the call with a try-again sentence and the sign-in stays.
- A renewal writes only to the sign-in it started from. When the person withdrew and signed in again while the vendor was answering, the renewal or its refusal is dropped, the new sign-in stays as it is, and the call uses it.

## Withdrawing a sign-in

1. A person opens their sign-in address and presses **Withdraw my sign-in**.
2. The owner withdraws anyone's with `guard store sign-in withdraw --connection <connection> --actor <person>`, naming the person by their key's name; without `--actor` it withdraws every sign-in on the connection. The confirmation names the person. While a guard runs, the command asks that guard, at `--url` or its `--addr`, with the operator key held in the environment variable `--key-env` names, or the dev key on fakes.

Either way the guard calls the vendor's revoke address once when the package declares one, then deletes the row whatever the vendor said, with no soft-deleted copy. On fakes a single person's withdrawal keeps the row marked needs-sign-in instead, so `baori dev`'s sign-in list shows that person as needs-sign-in and the next run's first call to that end-user connection is refused with "connection <c> needs <person> to sign in again, because the sign-in was withdrawn: open <address>, then start the run again". Withdrawing every sign-in on a connection still deletes the rows. The confirmation says when the vendor could not be reached, offers no revoke, or the guard could not open its own copy to revoke it. Removing a connection or erasing a tenant withdraws every sign-in on it. Each sign-in, refused renewal and withdrawal leaves a guard log record naming who, whose and when, never a token.

## On fakes

On fakes the guard serves the same pages, and a sign-in completes on them with no vendor, no client id and no token. A per-person fake, one that takes a second argument, is given the run's person and never a token:

```js
export default {
  'list-events': (input, signedIn) => ({ items: calendars[signedIn?.person] ?? [] }),
}
```

A run with no person is refused with `connector-fake-sign-in`. Live, a run with no person on a connection that belongs to the end user, such as a run with no key, a system run or a dev run, is refused with a sentence that says the run has no person, and no link is minted. The Acme Shop calendar demo, in the `agents/tests/support/fixtures/calendar` folder of `examples/acme-shop`, runs on `@baori/connector-google-workspace` and reads the calendar for two people, and each sees only their own. The fixture holds the agent and its calendar tool but no route, so a route is needed under `baori dev` before a person can call it; the demo test writes one itself. `test/connection-sign-in-demo.test.ts` runs it end to end: a guard on fakes with two named keys, `baori connect --as` for each person while the guard runs, a sign-in on the guard's own pages, a run with each key, and the owner's withdrawal through the running guard. On fakes the guard checks the sign-in row only for a withdrawn sign-in; otherwise it does not yet check it before the fake answers ([TD-01M7DT9GQFVQ4HXAY0FJPSEJ68](../tech-debt/TD-01M7DT9GQFVQ4HXAY0FJPSEJ68.md)).

## What the owner and Egret see

`baori doctor` shows each connection on one line: signed in, expiring with when, or needs sign-in with the address. A connection that belongs to the end user shows a count of people, never names. While a live guard runs, doctor shows no sign-in rows: it asks that guard with the dev key and has no `--url` or `--key` flag, so the guard refuses it ([TD-01M7DZP3HRADJM4SF7K0J8E3SW](../tech-debt/TD-01M7DZP3HRADJM4SF7K0J8E3SW.md)). Use `baori connect` or `guard store sign-in states` with the operator key meanwhile. `guard store sign-in list` gives the owner a page of who is signed in.

Everything stays on the machine that runs the guard. What Egret may read is `guard store sign-in counts`: the count of people connected per connection and nothing else.
