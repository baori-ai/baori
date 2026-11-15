# Launch scope: ten items that ship before the public launch

Ruled by the owner on 10 November 2026, after comparing Baori and Egret with five competitors (LangChain, Mastra, CrewAI, n8n, Amazon Bedrock AgentCore) and looking at what they do that we do not. The same list is recorded in the Egret repository (`baori-ai/egret`: `docs/decisions/2026-11-10-launch-scope.md` and section 46 of its build brief) and in the project files, so all three agree.

Five items were proposed for before launch and five for right after it. The owner moved all ten before launch.

This page says what each item means in the framework, what exists today, and when it is done. "Today" is commit `da3dd9d` of 10 November 2026.

Updated on 12 November 2026: the memory and knowledge contracts (L4) are designed and ruled, the helpdesk and CRM connectors are chosen (L1), and the driver for hosted OpenAI-format services is part of the launch (L2). The design is `docs/design/memory-and-knowledge.md`; the summary is `docs/design/decisions-47-51.md`.

## The ten items

| ID | Item | What it means in the framework | Today | Done when |
| --- | --- | --- | --- | --- |
| L1 | A first set of connectors | Three layers, below | Layers one and two and the conformance suite are built, with eight first-party connectors: Stripe, Slack, Zendesk, HubSpot, Google Workspace, GitHub, email and Postgres. All eight play on fakes with no key and run live through the guard's fence when live tools are on, as MCP and API description tools do. Postgres is also proven against a real Postgres server in the store-postgres CI job; the other seven are proven only against the fixture server, since no vendor smoke has yet been run against a vendor ([TD-01M7GQ4J2T8B5M0R7C3Y6N1PZA](instructions/tech-debt/TD-01M7GQ4J2T8B5M0R7C3Y6N1PZA.md)). Gmail reading is for test users only until Google's restricted-scope review (owner ruling D-01M7FQ2Q98SW34ADPC5SG7RKMS). Connector event triggers were built on 15 November 2026: HubSpot, Zendesk, GitHub and Stripe declare their first events with shapes and fake samples, a webhook route subscribes with `.on`, and the guard starts one run per event, at most 100 per delivery, with a resent event starting none; the lead follow-up example uses it. Registering the webhook with the vendor stays a manual step ([TD-01M7GM4D6T41KXPF1BPPAGWH0D](instructions/tech-debt/TD-01M7GM4D6T41KXPF1BPPAGWH0D.md)). See [connectors](instructions/connectors/README.md) and [webhooks](instructions/webhooks/README.md#one-run-per-event) | Each example agent uses at least one connector, `baori doctor` shows every connection, and Play runs with no key |
| L2 | More than one model provider | A second and third model driver | **Done.** `@baori/model-anthropic`, `@baori/model-openai` and `@baori/model-local` exist; answers are streamed and the budget is reserved before each call. Built on 15 November 2026: `@baori/model-compatible`, one driver for any hosted OpenAI-format service through the Transport fence, with Mistral tested and named (fixture tests and an opt-in smoke) | The open point is closed, below |
| L3 | Three example agents to copy | Refund, support triage and lead follow-up, each a small complete project that plays on fakes | One of three: `examples/acme-shop` holds the refund agent | Each example goes from the create command to a playing run in under a minute, with no key |
| L4 | The interface for memory and knowledge | Two small contracts in the core, each with a conformance suite, settled before any driver is written | Designed and ruled on 12 November 2026 ([the design](design/memory-and-knowledge.md)). Nothing is built | The contracts are in the core, and a fake driver for each passes its suite |
| L5 | A five-minute tracing guide | The OpenTelemetry export from the guard, in the GenAI conventions, and one page that takes a reader from a running agent to traces in Langfuse or Grafana | Built on 15 November 2026: one `otlp` connection turns on one trace per run (run, step, model call, tool call and approval spans in the GenAI conventions), sent through the Transport fence, retried and dropped without touching the run; content stays out unless the agent sets `captureContent`. The page is `docs/instructions/telemetry/README.md` | A person who has never done it follows the page in five minutes (manual check, not yet done) |
| L6 | Memory and knowledge | Remembering a customer across runs, and search over the owner's own documents, with first drivers | Built on 13 November 2026: the Postgres drivers on the store's database, search by words and by meaning with pgvector, `baori knowledge:sync` and its schedule, the folder, Google Drive, Notion and SharePoint sources (SharePoint on fakes only), and the shoe shop triage example. Out of scope, recorded: the lead follow-up example, the learning loop beyond its hooks, run search screens (L8) and Mistral (L2). Open: a changed embedding model is not yet re-read by the sync (TD-01M7AQ8TP1SJ5C8BKCFR88X0NY) | Below |
| L7 | About thirty connectors, and community publishing | The connector conformance suite, the make command for a package, the "support this with Baori" workflow of section 6, and a listing of verified packages | Section 6 of the requirements describes it; none of it is built | Thirty connectors pass the suite, and a package from outside this repository is listed |
| L8 | Finding a bad run | The guard serves run search (by agent, status, error code and time) and cost per run. The receipt carries each eval's name, score and threshold | Built on 15 November 2026, the framework half: store version 6 with search columns on both stores, `GET /api/runs` filters and `GET /api/runs/codes`, cost per run from usage events (unknown shown as a dash), the console's filter bar with an always-open error-code picker showing each code's run count and catalog description, filters kept in the page address, and a note while older runs are still being filled, proven in two clicks by a page test, and `eval.scored` rows on the receipt (no eval runner produces them yet). Egret's production view is the other repository | A failed run is found by its error code in two clicks, in the console and in Egret's production view |
| L9 | Approvals in Slack and Teams | The two channel packages of section 7.7, with buttons for low and medium risk | Built on 15 November 2026: Slack and Teams cards and answers through the customer's own app or Azure bot, on fakes end to end, the same card content and change form in both, every answer through the one check path; a Teams answer is taken only after its Bot Framework token and tenant are checked. Proven by `test/teams-channel-acceptance.test.ts`; the Teams live check waits for a tenant and a bot | An approval answered in each channel moves the run, and the same person in two channels counts once |
| L10 | Sign-in for tools per end user | A connection that belongs to one end user. The guard holds that person's token; the sign-in page is served by the guard at the console address | Built: the guard's hosted sign-in, per installation and per end user, with custody, refresh and withdrawal; the calendar demo runs on fakes | Below |

## L1 in detail: the three layers of connectors

1. **Any MCP server works as a connection.** A connection names an MCP server. Its tools become tools an agent is granted as read or write, like any other. The tool list is pinned at build, so a tool whose description changes stops the build until a person accepts it. Recorded answers make the fake, so Play works without the server.
2. **A generic HTTP connector that reads an API description.** Given an OpenAPI description, the build writes typed tools with input and output schemas and a fake for each operation. It is code, at zero tokens. A call that changes something is marked as a write, so approvals apply to it.
3. **Six to eight connectors of our own,** each its own package named `@baori/connector-<name>`: Stripe, Slack, email, a Postgres database, GitHub, Google Workspace, one helpdesk and one CRM. Each declares its hosts, its scopes, read or write per tool and its data classes, ships its fake, and passes the connector conformance suite.

   Chosen by the owner on 12 November 2026: the helpdesk is **Zendesk**, with Intercom next. The CRM is **HubSpot**, then GoHighLevel, then Perspective as a lead source. Salesforce waits until an enterprise asks. The reasons are in section 7 of [the design](design/memory-and-knowledge.md).

Nobody else ships a fake with every connector. That is what keeps "alive in one minute with no key" true once real systems are involved.

## L2: the open point

The local driver accepts an address on the same machine only (localhost, 127.0.0.1 or ::1). A hosted service that follows the OpenAI format, such as Mistral, is therefore not covered. Mistral matters to European teams. Whether a driver for hosted OpenAI-format services is part of the launch is the owner's call.

**Ruled on 12 November 2026:** it is part of the launch. One driver serves any hosted service that speaks the OpenAI format, with Mistral as the first one tested and named. The address is declared in the connection, so the guard only lets the key go there, and a price per model is required (or zero for the business's own server), because hard budgets reserve the whole call at a pinned rate.

**Built on 15 November 2026:** `@baori/model-compatible` and the guard's `compatible` driver. The base address is declared in the connection and its host joins the connection's hosts; every call crosses the Transport fence to that host and port only, and a private server is reached only at its exact declared host and port over https. Mistral's chat models and `mistral-embed` are pinned with dated prices; any other model states its own price or the build stops. Mistral is proven by fixture tests and one opt-in smoke test. The local driver's same-machine-only rule is unchanged.

## L6 in detail: memory and knowledge

- **Memory.** An agent remembers facts about a subject, such as a customer, from one run to the next. Entries are keyed by tenant and subject, carry a data class, and follow retention and deletion like every other record. Reading and writing memory are steps: retried, logged, and drawn on the living view. In fakes mode memory is a fake like any other.
- **Knowledge.** An agent searches the owner's own documents. A command brings documents in. Embeddings are model calls made by the guard, so they are budgeted and the worker never holds a key. Every result carries its source and its data class, and text from a document is marked untrusted.
- **First drivers:** Postgres for both (suggested `@baori/memory-postgres` and `@baori/knowledge-postgres`), because production already runs on Postgres.
- **Done when:** the support triage example remembers a returning customer and answers from a small set of documents, on fakes and live, and the living view shows both.

Since 12 November 2026 both contracts are designed: [memory and knowledge: the contracts](design/memory-and-knowledge.md). What that design adds to the lines above:

- **Memory** is a small typed record per subject, looked up exactly, with no model call. A flow reads `recall … about` and `remember … with`. All rules live in the guard; a driver is simple storage.
- **Knowledge** is one set fed by many sources: a folder in the app with no configuration, and connections (Google Drive, then Notion, then SharePoint). A flow reads `search … for`. Search works by words with no key, and by meaning as well when an embedding model is configured. One search returns at most 2 KB of whole passages, each with its source.
- **Done when, as two demos:** one week in a small online shoe shop. "It knows who is writing" (memory) and "it answers from the documents they already have" (knowledge). Each story has a list of checks behind it that code can verify, on fakes and live (section 8 of the design).
- **Two build runs follow:** the contracts, then the drivers (section 10 of the design). The drivers need the durable store first: the runtime keeps runs in memory only today.

## L10 in detail: sign-in for tools per end user

- A connection can be marked as belonging to the end user. Each end user signs in to the outside tool once, on a page the guard serves at the console address (`--console`, which defaults to the guard's own address, so both readings hold).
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

Updated 12 November 2026.

Settled on 11 and 12 November 2026:

- **The shape of the memory and knowledge contracts (L4).** Both are ruled, with their conformance suite outlines and acceptance demos (decisions 47, 48 and 51).
- **Which helpdesk and which CRM are in the first set (L1).** Zendesk, then Intercom. HubSpot, then GoHighLevel, then Perspective as a lead source; Salesforce only when enterprise comes in (decision 49).
- **Whether a driver for hosted OpenAI-format services is part of the launch (L2).** Yes, with Mistral first (decision 50).

Still open:

- The order of these items inside the build order of section 14 of the requirements. The owner's word on 11 November 2026 was not to worry about the sequence. One fact for whoever orders them: the runtime has no durable store yet (checked at `cf38129`), and the L6 Postgres drivers need one.
- Which file types the Google Drive knowledge source reads at launch, and where SharePoint is tested.
- The starting numbers for shaping a search result (the passage size, and when a passage fits well enough), to be tuned by the first evals.
