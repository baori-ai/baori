# Mailchimp: research and path

Research step R-mailchimp, done before any code. Every fact below was read on Mailchimp's own developer pages on 17 November 2026. A fact not found there is written as not found.

## Path

The HTTP executor on the Marketing API. Mailchimp's MCP server searches its documentation, not an account: "This searches documentation, not your Mailchimp account", and it "works without a Mailchimp credential". No MCP server an API key can reach exists, so the package names the five calls it needs.

## Vendor facts

| Fact                                                                                                                                               | Source                                                                                                                                                                             |
| -------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The MCP server at `https://mailchimp.com/developer/_mcp/server` searches the docs only; to act on an account, call the API                         | [MCP server](https://mailchimp.com/developer/marketing/build/ai-tools/mcp-server/)                                                                                                 |
| Calls go to `https://{dc}.api.mailchimp.com/3.0`, the data centre named by the end of the key                                                      | [quick start](https://mailchimp.com/developer/marketing/guides/quick-start/)                                                                                                       |
| A key or OAuth 2 token is sent as basic auth with any user name, or as `Authorization: Bearer TOKEN`                                               | [authentication](https://mailchimp.com/developer/marketing/api-concepts/authentication/)                                                                                           |
| A key carries full access to its account; no read-only or endpoint-limited key exists; keys do not expire                                          | [API keys](https://mailchimp.com/developer/marketing/api-concepts/authentication/api-keys/)                                                                                        |
| A member is named by the MD5 hash of its lowercase email address                                                                                   | [methods and parameters](https://mailchimp.com/developer/marketing/docs/methods-parameters/)                                                                                       |
| Get member and add or update member also accept the email address or contact id in place of the hash                                               | [get member](https://mailchimp.com/developer/marketing/api/lists/members/get-member/), [upsert member](https://mailchimp.com/developer/marketing/api/lists/members/upsert-member/) |
| The upsert body needs `email_address` and `status_if_new` for a new member; statuses are subscribed, unsubscribed, cleaned, pending, transactional | [upsert member](https://mailchimp.com/developer/marketing/api/lists/members/upsert-member/)                                                                                        |
| Add or remove member tags takes `tags`, each `name` and `active` or `inactive`, and answers 204 with an empty body; the page names the hash only   | [member tags](https://mailchimp.com/developer/marketing/api/lists/members/create-member-tag/)                                                                                      |
| List campaigns takes `count` (at most 1000), `offset`, `type`, `status`, `list_id`, send and create times and sort                                 | [list campaigns](https://mailchimp.com/developer/marketing/api/campaigns/list/)                                                                                                    |
| 10 simultaneous connections per user, then 429; at very high volume a 429 or 403 with no JSON body; a 120 second timeout                           | [rate limits](https://mailchimp.com/developer/marketing/api-concepts/rate-limits-and-timeouts/)                                                                                    |
| List webhooks post `application/x-www-form-urlencoded`; retries over 75 minutes; a hard-to-guess secret in the URL is advised                      | [webhooks](https://mailchimp.com/developer/marketing/api-concepts/webhooks/)                                                                                                       |
| Optional signing: `X-Mailchimp-Signature: t=<unix>,v1=<hex>`, HMAC-SHA256 of `<t>.<raw body>`, a 5 minute window, the secret shown once            | [webhooks](https://mailchimp.com/developer/marketing/api-concepts/webhooks/)                                                                                                       |
| A delivery id on a webhook                                                                                                                         | not found                                                                                                                                                                          |

## Choices

- **The host per connection.** `siteHost: ".api.mailchimp.com"` with no fixed host, as Zendesk and Shopify do: each connection names its exact data centre host in `site`, and that host alone joins its hosts. The host is a plain setting, never parsed out of the key.
- **Bearer sign-in.** `signIn: { kind: 'key' }`, so the one key setting is all a connection needs. Basic auth would make the key the password and a throwaway the user name, two settings for one secret.
- **Five tools, five calls.** Each has its own operation and only its own fields, and a test proves each refuses another's. `upsert-member` cannot set tags, interests or marketing permissions; `tag-member` cannot set a status or merge fields.
- **The member hash.** Neither the guard nor the package computes MD5. The get and upsert tools take the email address, which those endpoints accept; `tag-member` takes only the hash, which `get-member` answers as `id`, since its page names nothing else.
- **No campaign send.** It emails a whole audience, a broadcast far wider than one action, and cannot be undone.
- **Scopes of its own.** `read` and `write`, as Twilio and WooCommerce name.
- **Rate limits.** Writes declare `accepted: false`: a 429 or a lost answer ends them at once. A read answered 429 is retried with the guard's backoff, or `Retry-After` if Mailchimp sends one.
- **No webhook.** The signature is Stripe's form in `X-Mailchimp-Signature`, which the stripe scheme does not read, the body is a form the stripe scheme does not parse, and no delivery id lets a repeat count once. Unsigned deliveries are never trusted as data.

## Unconfirmed

- Whether a signed webhook body is a form or JSON: the page says form, and its sample code parses JSON.
- Whether a 429 carries `Retry-After`.
- Whether the tags endpoint takes an email address in place of the hash.
