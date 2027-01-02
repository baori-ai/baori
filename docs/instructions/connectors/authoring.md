# Writing a connector

A connector package gives a connection its tools as data. This page covers the scaffold, the `baori` block and the conformance suite. How a project uses a package is on the [connectors page](README.md).

## Start with the scaffold

```console
$ npx baori make:connector tickets
Wrote the connector package @baori/connector-tickets to connector-tickets/, with one example tool.
Run the connector suite on it: npm test --prefix connector-tickets
```

- The name is the driver a connection will name. The package is `@baori/connector-<name>`.
- `--scope <scope>` names the package `@<scope>/baori-connector-<name>` instead.
- It writes the folder `connector-<name>` under where it runs and nowhere else. A folder that is already there is never touched, and the command stops.
- The files come from fixed templates. No model is asked.
- The new package passes the suite as written, with one example tool, `get-item`.

| File                       | Holds                                         |
| -------------------------- | --------------------------------------------- |
| `package.json`             | The package and its `baori` block             |
| `openapi.json`             | The API description of the operations         |
| `fake.js`                  | One function per tool, which answers on fakes |
| `index.js`, `index.d.ts`   | The `baori` block as the export `connector`   |
| `test/conformance.test.js` | The one call that runs the suite              |
| `README.md`                | What the package is                           |

## The baori block

```json
"baori": {
  "driver": "tickets",
  "kind": "connector",
  "env": ["TICKETS_API_KEY"],
  "hosts": ["api.tickets.example"],
  "scopes": ["items:read"],
  "description": "openapi.json",
  "fake": "fake.js",
  "version": "2026-01-01",
  "encoding": "json",
  "suite": 1,
  "baori": ">=0.1.0",
  "tools": {
    "get-item": {
      "operation": "getItem",
      "access": "read",
      "scopes": ["items:read"],
      "required": ["id"],
      "fields": { "id": "public", "name": "internal" }
    }
  }
}
```

| Field                 | Says                                                                                                                                                                                                                                                                                                                                                  |
| --------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `driver`              | The driver id. It must be the name of the package                                                                                                                                                                                                                                                                                                     |
| `env`                 | The names of the env keys. Never a value                                                                                                                                                                                                                                                                                                              |
| `hosts`               | Every host the package may reach. A connection cannot add one                                                                                                                                                                                                                                                                                         |
| `scopes`              | The scopes the package asks of the far side                                                                                                                                                                                                                                                                                                           |
| `description`, `fake` | The API description file and the fake file                                                                                                                                                                                                                                                                                                            |
| `version`, `encoding` | The API version the schemas were written against, and how a body is encoded (`json` or `form`)                                                                                                                                                                                                                                                        |
| `suite`               | The version of the suite the package passes                                                                                                                                                                                                                                                                                                           |
| `tools`               | Each tool: its `operation` in the description, its `access`, and a data class for each field in `fields`. An optional `required` lists input field names the build adds to the tool's input schema as required; a name the operation does not take stops the build, and the suite fails it as wrong shape. `make:connector` writes `required: ['id']` |

A write also states its idempotency. The Stripe refund does it like this:

```json
"create-refund": {
  "operation": "PostRefunds",
  "access": "write",
  "idempotency": { "accepted": true, "header": "Idempotency-Key" }
}
```

A read tool that gives a long list a page at a time declares a `pages` block, so a loop or a knowledge sync goes through ten records or ten million with the same code and the developer never sees a page. Google Drive's file list does it like this:

```json
"list-files": {
  "operation": "listFiles",
  "access": "read",
  "pages": { "bookmark": "pageToken", "next": "nextPageToken", "items": "files", "id": "id", "size": "pageSize" }
}
```

`bookmark` is the input field that takes the bookmark of the next page, `next` the output field that gives the next one (a link is read for its token), `items` the output field that holds the page's list, and the optional `id` the field of each item that holds the far side's record id, which keys a loop's items. An optional `done` names a bookmark given only on the last page, and `size` the input field that takes the page size. A `bookmark` the operation does not take stops the build. A read tool with no `pages` block is one page. A flow goes through such a tool with `.each('orders', tool('shop/list-orders'), (item) => [...])`; if the far side refuses an old bookmark, the guard reads again from the start, leaves out the items already handled and records `loop.restarted`.

A tool declared read on an operation that writes stops a project's build. The block is checked against the contract's `connector.json` schema, and a block the contract refuses stops the build.

## Signing the events it sends

A far side that sends events declares how it signs them, once, as data in a `webhook` block. It names a scheme the guard verifies (`stripe`, `slack`, `hmac-sha256`, `hubspot-v3` or `github`), the env key of the signing secret, also listed under `env`, and where a delivery carries its id. A vendor that posts events from many accounts to one address also names `account`, the top-level event field that names the account, such as `portalId`; a connection of the package then sets its own `account`, and an event from another account starts nothing:

```json
"webhook": { "signing": "stripe", "secret": "STRIPE_WEBHOOK_SECRET", "deliveryId": { "field": "id" } }
```

The build copies it onto each connection of the package as names only. A project then routes events in with `entry.webhook('<source>', Agent).signedWith('<connection>')`; see [Webhooks](../webhooks/README.md). The suite is version 3: a package that passes it records `"suite": 3`.

### The events it sends

The `webhook` block may also declare the events the vendor sends, under `events`: where an event names its type (a top-level `field` or a `header`, an `action` field joined with a dot, and a `prefix` taken off), where it carries its own `id`, when it happened (`occurredAt`, a field in `ms`, `s` or `iso`), and each event it `emits` by name with its shape, a JSON Schema object of the fields it must carry. A shape never closes the object, so a field the vendor adds later still passes:

```json
"events": {
  "type": { "field": "type" },
  "id": { "field": "id" },
  "occurredAt": { "field": "created", "unit": "s" },
  "emits": {
    "invoice.paid": { "type": "object", "required": ["id", "type", "data"], "properties": { "id": { "type": "string" }, "type": { "type": "string" }, "data": { "type": "object" } } }
  }
}
```

The fake exports a sample of each event under `events`, by name, and the suite checks that each declared event has one and that its shape accepts it. A project subscribes an agent with `.on('<event>')` and gets one run per event; see [Webhooks](../webhooks/README.md#one-run-per-event). A package with no `events` stays valid, and its routes start one run per delivery. HubSpot, Zendesk, GitHub and Stripe declare their first events.

A `webhook` block also declares `registration`: the date (`checked`) and the vendor page (`source`) a finding was read on, and either `api` or `manual`, never both. `api` names the vendor API `server`, its `list`, `create` and `update` calls (`method` and `path`, `{id}` for the registration's id), the `encoding` (`json` or `form`), the fields of a registration's `address`, `events` and `id`, the list's `items`, a `secret` field the vendor issues on creating, and the `scope` its page says the calls need. Declare it only where the vendor's page says the connection's existing credential may register. `manual` says why not and where the operator pastes the address and events, which `baori doctor` prints:

```json
"registration": { "checked": "2026-11-17", "source": "https://vendor.example/docs/webhooks", "manual": "Set this URL in the app's webhook settings." }
```

A write that sends to, invites or posts for people declares who it addresses, so its approval card always names them whatever a flow's `shows` lists. `addresses` maps each such input field, by its dotted path through objects and lists, to its role: `to`, `cc`, `bcc`, `replyTo` or `invitees`. `sender` says where its From comes from: `{ "connection": "mail.from" }` for a setting of the connection, `{ "field": "From" }` for an input field, or `{ "signedIn": true }` for the account signed in to the connection. A write whose input only looks like it addresses people, such as a HubSpot association's `to`, declares `"addresses": {}`. The build copies both into `.baori/tools.json`, and the guard and the framework read the same declaration.

A write that sends a message to people says where its words are, so the guard can start the first one with "This is an AI agent, not a person.": `"says": { "field": "text" }`, by its dotted path. Add `"markup": "parse_mode"` when another input says the text is `HTML` or `MarkdownV2`, so the sentence is escaped for it, and `"within": ["ticket_id"]` when the message names a conversation and no person. When an input says whether the write reaches the person or stays private, add `"when": { "field": "ticket.comment.public", "equals": true }`: only a write that holds that value carries the sentence and counts as having told them. A write with `addresses` and no `says`, such as an approved template, is named by the build with the sentence to put in it. Declare `says` only where the vendor's own description shows that the words reach a person. Where they may and it does not say so, declare the field with `"maySay": "reason"`: the guard adds nothing and the build names the write.

A package that carries an approval channel declares `"approvals": { "channel": "slack", "scopes": ["chat:write"] }`. The suite's approval channel rule checks that it also declares a webhook block, since every answer arrives signed, and that each scope the channel needs is in `scopes`. See [Approval channels](../approval-channels/README.md).

## The fake

`fake.js` exports one function per tool, by the tool's name. It gets the input and gives the answer:

```js
export default {
  'get-item': (input) => ({ id: String(input?.id ?? 'item_1'), name: 'An example item' }),
}
```

The fake answers every tool with a value the tool's output schema accepts. It must not put a key's value into an answer, an error or a printed line.

## The conformance suite

The suite is `baori/connector`. A package runs it in its own test:

```js
import { join } from 'node:path'

import { connectorSuite } from 'baori/connector'

connectorSuite(join(import.meta.dirname, '..'))
```

It registers one `node:test` check per rule. It reads the package as data and runs only its fake. It needs no key and no network.

| Rule                                                      | Fails when                                                                                                                                                                          |
| --------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| wrong shape                                               | The package cannot be read, or its block is not what the contract accepts                                                                                                           |
| host not declared                                         | The description names a host the block does not declare                                                                                                                             |
| write not marked                                          | An operation that writes is not declared a write                                                                                                                                    |
| write with no idempotency statement                       | A write does not state its idempotency                                                                                                                                              |
| write that addresses people with no addressee declaration | A write whose input has a field such as `to`, `cc`, `attendees`, `channel` or `chat_id`, at any depth, has no `addresses`, or the declaration names a field the input does not take |
| fake does not answer                                      | A tool has no fake, or its answer fails the output schema                                                                                                                           |
| secret in output                                          | A key's marker shows up in an answer, an error or a printed line                                                                                                                    |
| events with no signing method                             | A `webhook` block names no scheme, a scheme the guard does not verify, or a secret key its `env` does not list                                                                      |
| event sample does not fit its shape                       | An event the `webhook` block declares has no sample under the fake's `events` export, or its shape refuses the sample                                                               |

- The checks that read data run first. The checks that run the fake run only once the data is sound, so one defect gives one rule.
- For the fake checks, the suite sets a marker for every env key the package declares. It calls each tool with an input its schema accepts, and then with inputs the tool may refuse.
- A finding is one sentence that names the package, the rule, the tool when one is at fault, and what to do.
- `connectorFindings(folder)` gives the same checks as values, for a tool that wants them. The exports are in [the API page](../../../packages/baori/api.md).

## Support this with Baori

One actor, a package author outside this repository, goes from a vendor to a passing package. Code writes everything it can; a person writes only mappings and prose; the suite decides when it is done.

1. Find what the vendor publishes: an official MCP server, or an API description (OpenAPI 3.0 or 3.1).
2. With an API description, run `baori make:connector <name> --scope <your scope> --from <file>`. It writes one tool per operation (`--only <operationId,...>` keeps a few), read for GET and HEAD and write otherwise, every write stating it takes no idempotency key, the hosts of its servers, every field classed `personal` and a fake from the description's examples.
3. With an MCP server, run `baori make:connector <name> --scope <your scope> --mcp <https address>`. It writes the `mcp` block, the server's host as the one host, and an empty pin and recorded answers. Pin the server's tools into `pinned.json`, record an answer per tool into `answers.json`, mark the read tools in `mcp.read`, and give each tool its scopes and a class per field under `mcp.tools`.
4. Write what the command lists as left for a person: each tool's scopes, lower each field's class you have checked, and the README prose.
5. Run `npm test`. Suite version 4 checks a package backed by an MCP server by its pin and answers: the pin matches its own hashes, every pinned tool has a recorded answer its output schema accepts, the read list names only pinned tools, every field is classed, no tool asks past the package's scopes and no recorded answer holds a key.

A project that installs an MCP-backed package gets the pin and answers it ships on its first build, in `.baori/pinned/`. A server that later lists a tool differently, or a newer package whose pinned description or read marking changed while the build cannot ask the server, stops the build naming the tool until `baori connections:accept <connection>`.

## Publishing and the verified listing

1. Keep the package in its own repository. `--scope` wrote `.github/workflows/baori-suite.yml`: on every push it runs `npm test` on Node 26 with no key and no secret, against the exact baori the package pins.
2. Publish the package to npm under your own scope, `@<scope>/baori-connector-<name>`. The `@baori` scope is this repository's own, and a driver id another listed package holds is refused.
3. Fork the Baori repository and run `npm run listing:add -- @<scope>/baori-connector-<name>@<version>`. It packs that exact version, reruns the suite on it in a sandbox (no write, no network, no child process, no environment), and writes your entry to `verified-packages.json` only on a pass. A failing package is refused with the checks that failed, and the file is left as it was.
4. Open a pull request with that one change. The `verified-packages` workflow runs `npm run listing:check` on pull_request only, with a read-only token and no secrets: it reruns the suite on every entry and fails on any entry the suite does not give again.
5. The flow ends when the pull request is merged and your entry is in `verified-packages.json`. A newer passing version replaces the older entry; delisting is a revert of the entry.

## The first-party packages

| Package                                                                                       | Tools                                                                                                                                                         |
| --------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`@baori/connector-stripe`](../../../packages/connector-stripe/README.md)                     | `retrieve-customer`, `retrieve-charge`, `retrieve-payment-intent` (read), `create-refund` (write)                                                             |
| [`@baori/connector-slack`](../../../packages/connector-slack/README.md)                       | `lookup-user`, `lookup-channel` (read), `post-message`, `reply-to-message` (write)                                                                            |
| [`@baori/connector-zendesk`](../../../packages/connector-zendesk/README.md)                   | `get-ticket`, `list-ticket-comments`, `search-tickets` (read), `add-comment`, `update-status` (write)                                                         |
| [`@baori/connector-hubspot`](../../../packages/connector-hubspot/README.md)                   | `get-contact`, `search-contacts`, `get-deal`, `search-deals`, `search-notes` (read), `create-contact`, `update-contact`, `update-deal`, `create-note` (write) |
| [`@baori/connector-google-workspace`](../../../packages/connector-google-workspace/README.md) | `search-messages`, `read-message`, `list-events` (read), `send-message`, `create-event` (write)                                                               |
| [`@baori/connector-github`](../../../packages/connector-github/README.md)                     | `get-issue`, `get-pull-request`, `search-issues` (read), `add-comment`, `create-issue` (write)                                                                |
| [`@baori/connector-email`](../../../packages/connector-email/README.md)                       | `search-mail`, `read-mail` (read), `send-mail` (write)                                                                                                        |
| [`@baori/connector-postgres`](../../../packages/connector-postgres/README.md)                 | none of its own: each statement a `postgres` connection declares becomes a read or write tool                                                                 |

Each is on npm, at the version of the Baori release. Each plays on its fake with no key and runs live through the guard, as [Running connectors live](live.md) says. Each runs the suite with `npm test --workspace packages/connector-<name>`.

## Not built yet

- Registering through a vendor API that holds one topic per registration, sets one address per bot or number, is a GraphQL mutation, or needs a person's sign-in (WooCommerce, Telegram, Twilio, Shopify, GitHub, Zendesk): those print the paste lines for now.
- The verified listing (L7).
