# Launch scope: ten items that ship before the public launch

Ruled by the owner on 10 November 2026, after comparing Baori and Egret with five competitors (LangChain, Mastra, CrewAI, n8n, Amazon Bedrock AgentCore) and looking at what they do that we do not. The same list is recorded in the Egret repository (`baori-ai/egret`: `docs/decisions/2026-11-10-launch-scope.md` and section 46 of its build brief) and in the project files, so all three agree.

Five items were proposed for before launch and five for right after it. The owner moved all ten before launch.

This page says what each item means in the framework, what exists today, and when it is done. "Today" is commit `da3dd9d` of 10 November 2026.

## The ten items

| ID | Item | What it means in the framework | Today | Done when |
| --- | --- | --- | --- | --- |
| L1 | A first set of connectors | Three layers, below | Layers one and two and the conformance suite are built, with Stripe and Slack as the first two packages. MCP tools run live through the guard; API description and package tools play on fakes only. See [connectors](instructions/connectors/README.md) | Each example agent uses at least one connector, `baori doctor` shows every connection, and Play runs with no key |
| L2 | More than one model provider | A second and third model driver | **Done.** `@baori/model-anthropic`, `@baori/model-openai` and `@baori/model-local` exist; answers are streamed and the budget is reserved before each call | One open point, below |
| L3 | Three example agents to copy | Refund, support triage and lead follow-up, each a small complete project that plays on fakes | One of three: `examples/acme-shop` holds the refund agent | Each example goes from the create command to a playing run in under a minute, with no key |
| L4 | The interface for memory and knowledge | Two small contracts in the core, each with a conformance suite, settled before any driver is written | Not started | The contracts are in the core, and a fake driver for each passes its suite |
| L5 | A five-minute tracing guide | The OpenTelemetry export from the guard, in the GenAI conventions, and one page that takes a reader from a running agent to traces in Langfuse or Grafana | Telemetry is in the build order of the requirements (section 14) and not built | A person who has never done it follows the page in five minutes |
| L6 | Memory and knowledge | Remembering a customer across runs, and search over the owner's own documents, with first drivers | Not started | Below |
| L7 | About thirty connectors, and community publishing | The connector conformance suite, the make command for a package, the "support this with Baori" workflow of section 6, and a listing of verified packages | Section 6 of the requirements describes it; none of it is built | Thirty connectors pass the suite, and a package from outside this repository is listed |
| L8 | Finding a bad run | The guard serves run search (by agent, status, error code and time) and cost per run. The receipt carries each eval's name, score and threshold | Run pages and cost events exist; search does not; the receipt is not built | A failed run is found by its error code in two clicks, in the console and in Egret's production view |
| L9 | Approvals in Slack and Teams | The two channel packages of section 7.7, with buttons for low and medium risk | Partly built: Slack cards and answers through the customer's own app, on fakes end to end; Teams pending | An approval answered in each channel moves the run, and the same person in two channels counts once |
| L10 | Sign-in for tools per end user | A connection that belongs to one end user. The guard holds that person's token; the sign-in page is served by the console | Not started. Connections hold the owner's keys only | Below |

## L1 in detail: the three layers of connectors

1. **Any MCP server works as a connection.** A connection names an MCP server. Its tools become tools an agent is granted as read or write, like any other. The tool list is pinned at build, so a tool whose description changes stops the build until a person accepts it. Recorded answers make the fake, so Play works without the server.
2. **A generic HTTP connector that reads an API description.** Given an OpenAPI description, the build writes typed tools with input and output schemas and a fake for each operation. It is code, at zero tokens. A call that changes something is marked as a write, so approvals apply to it.
3. **Six to eight connectors of our own,** each its own package named `@baori/connector-<name>`: Stripe, Slack, email, a Postgres database, GitHub, Google Workspace, one helpdesk and one CRM. Each declares its hosts, its scopes, read or write per tool and its data classes, ships its fake, and passes the connector conformance suite.

Nobody else ships a fake with every connector. That is what keeps "alive in one minute with no key" true once real systems are involved.

## L2: the open point

The local driver accepts an address on the same machine only (localhost, 127.0.0.1 or ::1). A hosted service that follows the OpenAI format, such as Mistral, is therefore not covered. Mistral matters to European teams. Whether a driver for hosted OpenAI-format services is part of the launch is the owner's call.

## L6 in detail: memory and knowledge

- **Memory.** An agent remembers facts about a subject, such as a customer, from one run to the next. Entries are keyed by tenant and subject, carry a data class, and follow retention and deletion like every other record. Reading and writing memory are steps: retried, logged, and drawn on the living view. In fakes mode memory is a fake like any other.
- **Knowledge.** An agent searches the owner's own documents. A command brings documents in. Embeddings are model calls made by the guard, so they are budgeted and the worker never holds a key. Every result carries its source and its data class, and text from a document is marked untrusted.
- **First drivers:** Postgres for both (suggested `@baori/memory-postgres` and `@baori/knowledge-postgres`), because production already runs on Postgres.
- **Done when:** the support triage example remembers a returning customer and answers from a small set of documents, on fakes and live, and the living view shows both.

## L10 in detail: sign-in for tools per end user

- A connection can be marked as belonging to the end user. Each end user signs in to the outside tool once, on a page the console serves.
- The guard stores that person's token, keyed by tenant and actor. The worker never sees it.
- A tool call uses the token of the run's actor. When that person has not signed in, the call is refused with a sentence and the address of the sign-in page.
- A person can withdraw their sign-in, and the owner can withdraw anyone's.
- **Done when:** one example agent reads a calendar or a mailbox for two different end users, and each sees only their own.

## What does not change

- **More code, less AI.** Connector packages, fakes and the HTTP tools are written by code from descriptions. AI writes only mappings and prose, and the conformance suite decides when a package is done.
- **Keys stay with the guard.** This holds for connectors, for embeddings and for end users' tokens.
- **Nothing here runs on Eliyce's infrastructure.** Memory, documents, Slack and Teams messages and end users' tokens live where the agents run.
- **Files and voice, multi-tenancy, browser and computer use, and payments** stay after launch.

## Still to settle with the owner

- The shape of the memory and knowledge contracts (L4), before any driver.
- Which helpdesk and which CRM are in the first set (L1).
- Whether a driver for hosted OpenAI-format services is part of the launch (L2).
- The order of these items inside the build order of section 14 of the requirements.
