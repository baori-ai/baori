# Running connectors live

On fakes a connector tool answers from its fake and reaches nothing. In live mode the guard calls the tool itself: an MCP server, an API description tool or a connector package tool. The worker never holds a key and never reaches the network. This page says what a live call can reach, what it retries, and what you see when it is refused.

## Turn it on

`baori dev --live` runs models live and keeps every connector tool on fakes. To call the granted connector tools live as well, set the dev setting in `baori.config.ts`:

```ts
import { defineConfig } from 'baori'

export const config = defineConfig({ namespace: 'com.acme', dev: { liveTools: true } })
```

With `liveTools` on, `dev --live` starts the guard in live mode, needs every granted connection green in `baori doctor`, and prints the guard's own answer for each granted tool before the first run. The view's badge then names the tools and hosts a run reaches, such as `live tools: stripe/create-refund on api.stripe.com`. With the setting absent the badge says `tools on fakes`, and no request leaves the machine.

`baori doctor` lists, under `Tools, as the guard calls them in a live run:`, each granted tool as `● live-callable <tool> (reaches <hosts>)` or `○ not live-callable <tool>: <reason>`. The list is what `guard tools` answers, never worked out by the CLI.

## What a live call can reach

Every live request goes through one fence in the guard:

- Only `https` on a declared port, 443 unless the connection declares `live.ports`. Anything else is refused: `connection <name> may use only https on port [443], not http://...`.
- The host is looked up once, every address it answers is checked, and the guard dials the checked address itself, so a second lookup cannot move the call. An address on loopback, a private range, link-local, multicast or otherwise off the public internet is refused before a byte is sent: `the host <host> answers a private address, which a live run never reaches`.
- An IPv6 address that hides a private or metadata IPv4 is refused too (change 01M8HT3D7RWRDKE506V8H6E9JV, 28 November 2026): the NAT64 forms in `64:ff9b::/96` and `64:ff9b:1::/48`, 6to4 `2002::/16`, IPv4-compatible `::a.b.c.d`, Teredo `2001::/32` as one prefix, and the special-use IPv4 ranges `0.0.0.0/8`, `192.0.0.0/24`, `198.18.0.0/15` and `240.0.0.0/4`. The hidden IPv4 is judged by a closed fence, so a private opening or the loopback test switch never lets it through, and a redirect to such a name is refused the same way. The guard cannot know the prefix length of a `64:ff9b:1::/48` translator, so it reads the hidden IPv4 at every layout that fits (/48, /56, /64 and /96) and refuses the address when any reading is not public, and it refuses an address with bits 64 to 71 set. This is the safe reading and has a cost: a DNS64 on `64:ff9b:1::/96` with a zero suffix is refused. The well-known `64:ff9b::/96` is not affected. An IPv4-compatible `::a.b.c.d` with a public IPv4 is not refused.
- A redirect is never followed, and the second host gets nothing. A read answered with a redirect fails. A write answered with one, such as a 303 after a create, may have executed, so its outcome is `unknown` and the run parks.
- An answer larger than the connection allows is refused, whether it says its size or streams: `connection <name> answered more than <n> bytes`.
- No connection setting, config key or `connections.json` key can open loopback. Only the offline test fixtures can.
- A mail connection (transport `mail`, the email package) crosses the same fence over TLS on TCP: only its two declared server hosts, only its declared SMTP and IMAP ports, one checked lookup dialled by address, private and loopback refused, and the TLS handshake complete, implicit or after a STARTTLS upgrade that must be offered and must succeed, with the certificate checked against the declared host before any credential or message is sent. Plaintext is never used.
- A Postgres connection with statements (transport `postgres`) crosses the fence too, by `DialDatabase`: only the host and port it declares, which its url must name, one lookup dialled by address, and any address that host answers, public, private or this machine, since a database usually sits on a private network. The declared host may be written as an address, such as `host: '127.0.0.1'`: that one address passes the live host check, and the call is still bound to it and the declared port, so the same address on another port is refused. This narrows D-01M7D1VMN5C6DEMHJ8CWRFZGXE for Postgres and MySQL connections with statements only; every other connection, and any other address, still refuses loopback and private addresses. TLS follows the url's `sslmode`, verify-full when it names none.
- A MySQL connection (transport `mysql`) crosses the fence the same way, by `DialDatabase` to the host and port its dsn names, private or this machine included, with TLS checked when the dsn sets `tls=true`; see [MySQL](../../modules/connectors/features/mysql/technical.md).

The key is read from the guard's own environment after the step is authorized and any approval is bound. It never appears in an event, a log line, a refusal sentence, doctor output or the badge.

## The live policy

A connection whose tools the guard calls live (`openapi` or a connector package) may declare a policy in `config/connections.ts`. Anything left out keeps the safe default.

| Key                      | Default                                            | Bounds                                |
| ------------------------ | -------------------------------------------------- | ------------------------------------- |
| `live.timeout`           | The step's own deadline, or 30s when there is none | A duration from 1ms to 5m, like `10s` |
| `live.retries`           | 2                                                  | A whole number from 0 to 5            |
| `live.maxAnswer`         | 1 MiB                                              | 1 byte to 16 MiB                      |
| `live.ports`             | `[443]`                                            | Ports from 1 to 65535, each once      |
| `live.idempotencyHeader` | None                                               | A header name, like `Idempotency-Key` |

A value outside its bounds stops the build with a sentence naming the connection and the bound.

## Retries and writes

- A read is retried on a dropped connection, a timeout, a 429 or a 5xx, within the step's deadline. A 429 waits as `Retry-After` says, or a second when it says nothing, and is retried a bounded number of times; past the retries the step fails with `rate limited`. One kind of 429 is not retried: one with no `Retry-After` that carries `X-HubSpot-RateLimit-Interval-Milliseconds` or the error type `RATE_LIMIT` fails at once with `rate limited. Try again in <wait>`, the wait being that window or one second. When retries or time run out, the step fails with one sentence naming the time limit and the last failure, with the key taken out.
- A write is retried only when its tool declares an idempotency mechanism. Stripe's `create-refund` sends the operation id as `Idempotency-Key`; when its answer is lost after it executed, the guard asks once more with the same key and body and takes the replayed result.
- Once any attempt of a write has an unknown outcome, the run parks with the write `unknown` unless a later answer succeeds and passes the output schema. A 409 for a key still in progress, a 5xx past the retries or the step's deadline never turns it into a stated failure, so a fallback never runs for a write that may have executed.
- A write with no mechanism, such as Slack's `post-message`, is never retried. When its answer is lost the run parks with the write `unknown`.
- A tool may declare that an answer means failure, such as Slack's `ok: false`. The step then ends as a stated failure with the vendor's reason.

## Settling a parked write

The parked card in the living view asks whether the write happened. When later steps read the write's output, the card shows one input per field the output schema requires, and the guard checks the values. A value of the wrong shape is refused with `the settlement does not give the write's output`, naming the fields, and the write stays parked. A settled write is never sent again.

## What is not called live

The guard refuses, before it reads a key, a tool whose API description needs a header or cookie parameter, a multipart body, or a server with variables. `baori doctor` shows it as not live-callable with the reason ([TD-01M7GQ4HDR6Z0S9N2V5B3K8XWE](../tech-debt/TD-01M7GQ4HDR6Z0S9N2V5B3K8XWE.md)).

## Vendor smoke tests

`test/connector-live-smoke.test.ts` holds one opt-in read per first-party connector (Stripe, Slack, Google Drive, Notion, SharePoint). Each is off unless `BAORI_LIVE_SMOKE=1`, `BAORI_SMOKE_BUILD` (the folder holding a project's `connections.json` and `tools.json`), the connector's keys and `BAORI_SMOKE_<DRIVER>_INPUT` are set, and says which it lacks. Stripe runs only with a `sk_test_` key. Each makes exactly one read through the real fence and prints only how many fields came back. The smokes have not yet been run against the vendors ([TD-01M7GQ4J2T8B5M0R7C3Y6N1PZA](../tech-debt/TD-01M7GQ4J2T8B5M0R7C3Y6N1PZA.md)).
