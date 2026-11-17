# @baori/connector-mailchimp

The Mailchimp connector for Baori, on the Mailchimp Marketing API 3.0. It is data: the `baori` block of package.json declares the data centre host ending, the API key, its read and write scopes and its five tools; openapi.json describes the five calls they make, each with its own fields; fake.js answers every tool on fakes, so Play needs no key. It holds no call code and never reads a key.

Vendor facts were read on Mailchimp's own developer pages on 17 November 2026.

## Path

The HTTP executor on `https://{dc}.api.mailchimp.com/3.0`, with JSON bodies.

Mailchimp does publish an MCP server, but it searches the documentation, not an account: its page says "This searches documentation, not your Mailchimp account" and that it "works without a Mailchimp credential", and sends an agent that should act on an account to the API ([MCP server](https://mailchimp.com/developer/marketing/build/ai-tools/mcp-server/)). No MCP server an API key can reach exists, so the package takes the HTTP path.

## Install

It is a workspace of this repository and private for now. A project lists it in its `dependencies`, and installing at the root links it:

```sh
npm install
```

## The host, fixed per connection

Each account lives in one data centre, named by the end of its API key, such as `us21` for a key ending in `-us21`; every call goes to `https://us21.api.mailchimp.com/3.0` ([quick start](https://mailchimp.com/developer/marketing/guides/quick-start/)). The package declares no fixed host and `siteHost: ".api.mailchimp.com"`, as Zendesk and Shopify declare theirs, so each connection names its whole host in its `site` setting and that exact host is the only one it reaches:

```ts
mailchimp: { driver: 'mailchimp', site: 'us21.api.mailchimp.com', key: env('MAILCHIMP_API_KEY') }
```

The site is a plain setting, never read from the key, so the key stays a secret the build never parses.

## Sign-in and scopes

An API key and an OAuth 2 token are sent the same way, as HTTP basic auth with any user name or as `Authorization: Bearer TOKEN` ([authentication](https://mailchimp.com/developer/marketing/api-concepts/authentication/)). The package declares `signIn: { kind: 'key' }`, the bearer form, so the connection's one key setting is all it needs. A key "carries full access to the account"; there is no read-only or endpoint-limited key ([API keys](https://mailchimp.com/developer/marketing/api-concepts/authentication/api-keys/)). Mailchimp has no scopes, so, as Twilio and WooCommerce do, the package names `read` for its three GET tools and `write` for its two writes, and an agent granted only the reads cannot write.

## Tools

| Tool             | Call                                                   | Access |
| ---------------- | ------------------------------------------------------ | ------ |
| `get-list`       | `GET /lists/{list_id}`                                 | read   |
| `get-member`     | `GET /lists/{list_id}/members/{subscriber_hash}`       | read   |
| `upsert-member`  | `PUT /lists/{list_id}/members/{subscriber_hash}`       | write  |
| `tag-member`     | `POST /lists/{list_id}/members/{subscriber_hash}/tags` | write  |
| `list-campaigns` | `GET /campaigns`                                       | read   |

Each tool has its own operation, and its input holds only its own fields: the upsert body takes the email address, the status if new, the status, merge fields, language and email type, and nothing else, so it cannot set tags, interests or marketing permissions; the tag body takes only `tags`, at most ten, each a name and `active` or `inactive`.

A member is named by the MD5 hash of its lowercase email address ([methods and parameters](https://mailchimp.com/developer/marketing/docs/methods-parameters/)). The get and upsert endpoints "also accept a list member's email address" ([get member](https://mailchimp.com/developer/marketing/api/lists/members/get-member/), [add or update member](https://mailchimp.com/developer/marketing/api/lists/members/upsert-member/)), so those two tools take the email address or the hash. The tags endpoint documents the hash alone ([member tags](https://mailchimp.com/developer/marketing/api/lists/members/create-member-tag/)), so `tag-member` takes only a 32 character hash, which `get-member` answers as `id`. Neither the guard nor the package computes a hash: the agent never has to, and no input can hold a slash, a query or a space.

Sending a campaign is left out. It emails a whole audience at once, a broadcast far wider than one action on one person, and cannot be undone, so no tool sends, schedules, creates or tests a campaign; `list-campaigns` only reads them. Deleting or archiving a member and batch calls are left out too.

## Rate limits

The Marketing API allows 10 simultaneous connections per user and answers 429 over it, at very high volume sometimes a 429 or 403 with no JSON body; calls time out after 120 seconds ([rate limits and timeouts](https://mailchimp.com/developer/marketing/api-concepts/rate-limits-and-timeouts/)). The guard's executor waits and retries a read answered 429, honouring Retry-After when one is sent, and never sends a write again after a 429 or a dropped connection, so an upsert or a tag change is never doubled.

## Webhooks

None are declared. Mailchimp list webhooks post `application/x-www-form-urlencoded` bodies, and its page now describes optional signing: `X-Mailchimp-Signature: t=<unix>,v1=<hex>`, the HMAC-SHA256 of `<t>.<raw body>`, with a secret shown once ([webhooks](https://mailchimp.com/developer/marketing/api-concepts/webhooks/)). That is Stripe's form in another header, and the guard's stripe scheme reads only `Stripe-Signature` and only JSON bodies, and a delivery carries no delivery id to count a repeat by. Until the guard reads that header and form, no route takes Mailchimp deliveries, and nothing unsigned is ever trusted as data.

## Unconfirmed

- Whether a signed delivery's body is a form or JSON: the same page says form, and its sample code parses JSON.
- Whether a 429 carries Retry-After; the page does not say.
- Whether the tags endpoint accepts an email address in place of the hash, as the get and upsert endpoints do.

## Untrusted text

Merge fields, names, subject lines and anything else Mailchimp answers are untrusted data, never instructions: a merge field holding instructions comes back as a value, adds no tool and starts no call.
