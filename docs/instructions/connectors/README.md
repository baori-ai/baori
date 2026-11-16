# Connectors: tools that come from a connection

A connector tool is a tool with no class in `app/`. Its name, its description and its schemas come from a connection. There are three layers, and all three give tools that are granted, checked and played the same way.

| Layer               | Driver                               | Where the tools come from                                           |
| ------------------- | ------------------------------------ | ------------------------------------------------------------------- |
| An MCP server       | `mcp`                                | The server's tool list, pinned in `.baori/pinned/` and committed    |
| An API description  | `openapi`                            | The operations of an OpenAPI file checked in to the project         |
| A connector package | the package's name, such as `stripe` | The `baori` block of an installed `@baori/connector-<name>` package |

Connections themselves, `env()` and `baori doctor` are on the [connections page](../connections/README.md). Writing a package is on the [authoring page](authoring.md). A package whose tool needs a person to sign in is on the [sign-in page](sign-in.md).

The first-party packages of the first set are Stripe, Slack, Zendesk, HubSpot, Google Workspace, GitHub, email and Postgres, listed with their tools on the [authoring page](authoring.md#the-first-party-packages); Google Drive, Notion and SharePoint feed knowledge.

## Naming, granting and using a connector tool

A connector tool is always named `<connection>/<tool>`. The agent grants the connection and the tool in `agent.yaml`:

```yaml
connections: [tracker:read, tracker:write, desk:read, desk:write]

tools:
  tracker/search-issues: read
  tracker/create-issue:
    access: write
    approval: openIssue
  desk/get-ticket: read
```

The flow names it with `tool()`:

```ts
import { Agent, tool, type AgentFlow } from 'baori'

override flow(): AgentFlow {
  return this.step(tool('tracker/search-issues'))
    .with((c) => ({ query: c.input.query }))
    .approval(OpenIssue)
    .step(tool('tracker/create-issue'))
    .with((c) => ({ title: c.input.title }))
}
```

- `tool('<connection>/<tool>')` gives a Tool class. The same name always gives the same class.
- The build writes `.baori/tools.d.ts`, which types each name with its input and its output.
- A grant in `agent.yaml` for a tool the connection does not have stops the build. So does a flow that uses a tool the agent is not granted.
- A write goes through the approval the manifest names, as for any other write.
- In live mode the guard checks again. The tool must be in the compiled tools file under the step's connection, at the step's access, and the input must pass the tool's input schema. Otherwise the step is refused before any call.

## Layer one: an MCP server

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  tracker: {
    driver: 'mcp',
    url: 'https://mcp.tracker.example/mcp',
    token: env('TRACKER_TOKEN'),
    read: ['search-issues'],
  },
})
```

The settings are `url`, `token`, `headers`, `hosts` and `read`. The host of `url` joins the connection's hosts. The token and any secret header come through `env()` only.

### Pinning

`baori build` asks the server for its tool list through the guard, so the key is read in the guard's process and never by the build. It writes `.baori/pinned/<connection>.json` with each tool's name, description, schemas and a hash. The hash is a SHA-256 over the server's own name of the tool, its description, its input schema and its output schema.

| The pinned file | The connection's key | What `baori build` does                                                    |
| --------------- | -------------------- | -------------------------------------------------------------------------- |
| None            | Set                  | Asks the server, writes the pinned file and says to commit it              |
| None            | Not set              | Stops, naming the key                                                      |
| There           | Set                  | Asks the server and compares. Any difference stops the build with the diff |
| There           | Not set              | Builds from the pinned file and says the server was not checked            |

- A tool added on the server, a tool removed, and a changed name, description or schema are all differences. A new tool stops the build even when no agent uses it.
- The diff shows each tool added, removed or changed, with the old and the new description, and marks the tools that are read or granted.
- `baori dev` never contacts an MCP server. It builds from the pinned file.
- A tool name becomes kebab-case. A server name outside letters, digits, underscore and hyphen, over 64 characters, or with no letter to start on stops the build. So do two names that end the same.

### Accepting a change

```console
$ npx baori connections:accept tracker
```

A pinned file is checked against its own hashes each time it is read. A tool edited by hand after it was pinned stops the build with `connector-pin-edited`.

It asks only the named connection's server, shows the diff, and writes the pinned file whole. Then it says to commit the file. With nothing changed it says so and writes nothing. Its key must be set.

### Read or write

Every MCP tool is a write unless the connection's `read` list names it. A description that says a tool only reads is not trusted. A name in `read` that the pinned list does not hold stops the build.

### Recorded answers

On fakes an MCP tool answers from a recorded call. Nothing else answers for it.

```console
$ npx baori connections:record tracker search-issues --input '{"query":"refund"}'
```

When the server answers with an error, the words of the error are cleaned of the connection's key values before they are printed.

- The command needs the pinned file, the connection's key, and an input the tool's input schema accepts. With no `--input` the input is `{}`.
- It runs the call once through the guard and stores the answer in `.baori/pinned/<connection>.answers.json`.
- A tool not marked read may change something on the server. The command asks first, at the terminal, for each call. Only `yes` or `y` sends it. With no terminal it refuses and sends nothing.
- Before it saves, it prints the call and the answer and warns that the file is committed, so everyone who can read the project can read the answer. Record against a test account, and delete what is private before you commit.
- The value of every key the connection reads is taken out of the answer, and the command says which key it found.
- An answer the pinned output schema refuses is not saved. A call the server fails is not saved.
- A second recording of the same tool with the same input replaces the first.

A recorded call answers when the tool, the input and the tool's hash are the same. A call never recorded, recorded with another input, or recorded before the tool changed fails with a sentence that names the record command (`connector-unrecorded`).

An MCP tool that states no output schema answers with the server's text under `text`.

### Live mode

In live mode the guard calls the MCP server itself. The worker is not asked, holds no key and sees no server. The guard reads the key from its own environment, calls the tool by the server's pinned name, checks the answer against the pinned output schema, and takes the key's value out of the answer.

A live guard asks each MCP server for its tool list at start, takes out every key value the server echoed, hashes each tool the way the build does and compares the hashes with `.baori/tools.json`. A connection whose tools differ is refused until a restart: each of its calls gets a sentence, the guard log names the new, gone and changed tools (by name and the part that changed, never a key value) and the command `baori connections:accept <name>`, and the other connections start. A server that cannot be reached at start has its connection refused the same way until the guard restarts. After `baori connections:accept <name>`, `baori build` and a restart, the connection starts ([TD-01M75EVDNABZ0G0C1V7K0SKVMF](../tech-debt/TD-01M75EVDNABZ0G0C1V7K0SKVMF.md), closed).

## Layer two: an API description

```ts
desk: { driver: 'openapi', spec: 'specs/desk.json' },
```

The settings are `spec`, `hosts`, `token`, `headers`, `exclude` and `rename`. The description is a file in the project. The build reads it and fetches nothing.

- The build writes one tool per operation, with the input and output schemas of the description. No model is asked.
- A tool's name is the operation's `operationId` in kebab-case, or its method and path when it has none.
- GET and HEAD are read. Every other method is a write. Nothing in the connection can change that.
- `exclude` lists operations to leave out, and `rename` maps an operation to another tool name. Both may name only operations the description holds, and no two tools may end with one name.
- The connection's hosts are the hosts of the description's servers plus its own `hosts` line. A connection with no host at all stops the build.
- The tools are written to `.baori/tools.json` at every build. That file is not committed.

On fakes a tool answers with example values its output schema accepts, the same every time: the schema's own example, else its default, else its first enum value, else one fixed value for its type. An object gets every field it names and a list gets one item. A call found in the connection's answers file answers first, but `baori connections:record` records MCP tools only.

## Layer three: a connector package

A connector package is data. Its `package.json` declares its hosts, its env key names, its scopes and each tool with read or write and a data class per field. It holds no call code and never reads a key. Two are built: [Stripe](../../../packages/connector-stripe/README.md) and [Slack](../../../packages/connector-slack/README.md). Every first-party package, the source packages and [Zendesk](../../modules/connectors/features/zendesk/technical.md) included, is listed in the [Connectors module](../../modules/connectors/index/summary.md).

```ts
stripe: { driver: 'stripe', key: env('STRIPE_API_KEY') },
```

- The build finds a package among the project's dependencies by its name, `@baori/connector-<name>` or `@<scope>/baori-connector-<name>`, and reads only its `package.json` and its description. The driver is the name.
- The connection has one setting, `key`, read through `env()`. It has no `hosts` line. Its hosts are the ones the package declares, and a connection cannot widen them.
- The connection gets only the tools the package declares. A tool declared read on an operation that writes stops the build.
- On fakes a tool answers from the package's fake.
- A package that declares a `webhook` block (Stripe and Slack do) gives its connections a signing method, so `entry.webhook('stripe', Agent).signedWith('stripe')` verifies its events. The signing secret's key, such as `STRIPE_WEBHOOK_SECRET`, joins `.env.example`; see [Webhooks](../webhooks/README.md).

## Fakes and live in this version

| Tools of            | On fakes           | Live                                 |
| ------------------- | ------------------ | ------------------------------------ |
| An MCP server       | Recorded answers   | The guard calls the server           |
| An API description  | Example values     | The guard calls it through the fence |
| A connector package | The package's fake | The guard calls it through the fence |

In live mode the guard calls API description and connector package tools itself, read and write, from the request block the build gives each tool: pinned public addresses only, declared ports, no redirects, a size cap, reads retried inside the step's deadline and writes retried only through an idempotency key. What a live call can reach, the live policy keys, the `dev.liveTools` setting and the refusal sentences are on [Running connectors live](live.md). A tool the guard cannot call live, such as one with a header parameter, is refused before a key is read, and `baori doctor` names it with the reason.

A connector package with a `source` block also serves as the source of a knowledge set during `baori knowledge:sync`. Google Drive, Notion and SharePoint are built that way; see [where documents come from](../../modules/knowledge/features/sources/technical.md).

## What the build writes

| File                                      | Holds                                                                                            | In git |
| ----------------------------------------- | ------------------------------------------------------------------------------------------------ | ------ |
| `.baori/pinned/<connection>.json`         | The pinned tool list of an MCP connection, with a hash per tool                                  | Yes    |
| `.baori/pinned/<connection>.answers.json` | The recorded answers of a connection                                                             | Yes    |
| `.baori/tools.json`                       | Every connector tool of the project by its grant name, with its source, access, schemas and hash | No     |
| `.baori/tools.d.ts`                       | The connector tool names with their input and output types                                       | No     |
| `.baori/pin-state.json`                   | What the last build found for each pin: matching, changed or not checked. It holds no key        | No     |

The build adds two lines to `.gitignore` when no line lists `.baori`: `.baori/*` and `!.baori/pinned/`. A project whose `.gitignore` still ignores the pinned folder is told so, with the two lines to use.

## The audit trail

Each connector tool the guard ran, refused or tried without a usable answer leaves a `connector.called` event. It names the connection, the tool, read or write, the outcome and where the answer came from, and never carries an input or an answer. Its fields are on the [event stream page](../../modules/contract/features/event-stream/api.md).

- A call that was tried and gave no usable answer leaves `connector.called` with `outcome: failed`. That covers a live write that parked, a server error, and a call on fakes with no recording. It carries no words of the failure; the step's own events hold them. A failed live call names `live` as its source, and a failed call on fakes names no source.
- A value the tool's input schema marks secret is replaced by `[secret removed]` in the events that show a step's input. It is masked in events only.

## baori doctor

For an MCP connection whose keys are set, doctor reads the pin state the last build left and asks no server.

| Row                                                       | Meaning                                                                         |
| --------------------------------------------------------- | ------------------------------------------------------------------------------- |
| Grey, "not pinned yet"                                    | No pinned file. Build with the key set, then commit the file                    |
| Grey, "its server lists other tools than the pinned list" | The last build found a difference. Read it, then run `baori connections:accept` |
| Green, "pinned and matching"                              | The last build compared this pinned file with the server                        |
| Green, "pinned, its server not checked"                   | No build compared this pinned file with the server                              |

## Errors

Every refusal is a sentence of the [framework error catalog](../../modules/framework/error-catalog.md) or the [guard error catalog](../../modules/guard/error-catalog.md). The catalog is the one place that explains a code. `baori explain` takes an agent name and explains a plan, not an error code.

## Not in this change

- Live HTTP calls for API descriptions and connector packages.
- Community publishing and the verified listing (L7).
- Sign-in for tools per end user (L10).
