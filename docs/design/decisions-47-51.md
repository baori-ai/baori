# Decisions 47 to 51 (11 and 12 November 2026)

These continue the numbering of the decisions log kept in the design project. Decisions 38 to 45 are in `docs/design/decisions-38-45.md`; decision 46 is `docs/design/application-structure.md`.

They were ruled by the owner in the design session for L4 of the launch scope (`docs/launch-scope.md`). No code was written. The full specification, with every ruling and its time, is `docs/design/memory-and-knowledge.md`. The entries below are the summary; where they differ from that page, the page is right.

## The decisions


47. **The memory contract.** Ruled 11 Nov 2026, 23:26 ("All agreed") and 12 Nov 2026, 10:48 to 10:56. Carried items ruled 12 Nov, 13:57 ("Accepted").
    1. **Shape.** A typed record per subject, looked up exactly, with no model call and no embedding. Shapes only grow. A hard cap of 2 KB by default; a write past it is refused, never cut. A memory may have no subject.
    2. **What the developer writes.** A class with a subject kind and a shape, and flow lines: `.recall(X).about(...)`, `.remember(X).with(...)`, `.increment`, a capped `.append`, and `forget`. Memory is reached through flow lines only; a tool's own code cannot call it.
    3. **Who and where.** The subject is a kind on the class plus an id said once on the flow line. The tenant is in every key, stamped by the guard, one fixed value per installation until multi-tenancy ships. Three layers: one agent, a module, the whole business. The manifest grants read and write separately (`memory: [customer-notes:read, customer-notes:write]`).
    4. **All rules live in the guard; a driver is simple storage** with seven calls, on a wire contract `memory: 1` in `@baori/contract`. Any driver can be configured; none is needed to start.
    5. **Safety.** Last write wins on plain fields; `increment` and `append` are atomic; a retried write counts once. Trust is kept per field and survives across runs. Test, fakes and replay runs never write real memory.
    6. **People's data.** One command shows everything about a subject and one erases it, run history included. A "do not remember" marker. A person can correct a record on the console. A memory with personal fields is kept one year after the last write; reading does not extend it; the default sits on the class and can be changed.
    7. **Four rulings that reach beyond memory.** A: fields of the run input carry trust (free text is untrusted; ids, numbers and fixed choices are trusted). B: only trusted values may name the subject. C: the guard encrypts personal fields before storing them. D: decision 46 is amended, `c.actor` is one possible subject and not the default.
    8. **Around it.** The learning hooks (learned, waiting, versions). mem0, Zep and Letta come in as connections, not as memory drivers. A memory must beat no memory in the evals of decision 35.
    9. **Carried items.** A built-in `thread` subject and a ready-made `Conversation` memory; `remember` after the reply with `.orContinue()`; a purpose sentence on every class; the package prefix; a length limit on free text; what Egret sees (names, kinds, data classes, retention and counts, never content, ids, questions or document titles); the server's memory is called RAM in settings; classes are named as nouns for what is kept.
    10. In the plan: one new step kind, `memory`, with the verb inside. Events: `memory.recalled`, `memory.remembered`, `memory.forgotten`. On the living view: a notebook beside the flow.

48. **The knowledge contract.** Ruled 12 Nov 2026, 12:26 to 13:56.
    1. **Used through a flow line,** like memory: `.search(Policies).for(question)`. The model does not decide when to search. The tool form can be added later without breaking anything.
    2. **One knowledge set, many sources.** A folder in the app is the no-configuration start. A connection is available from day one too. Approved lessons feed the same set. `from` takes one source or a list.
    3. **Connections tested as sources, in order:** Google Drive, Notion, SharePoint ("free to test"). Any connector that can list what changed and read one document can be a source.
    4. **Search.** By words with no key, inside the database. By meaning as well when an embedding model is configured, with no code change. Embeddings are model calls made by the guard, budgeted.
    5. **How much comes back.** At most 2 KB by default; the developer can configure it.
    6. **Shaping** (the owner: "shaping and what you provide, that matters, not only the size"). Code does it by default: cut by structure, every passage keeps its address, rank by fit, fill the budget with whole passages, no repeats, and nothing when nothing fits. A knowledge class can switch on shaping by a model.
    7. **Data class.** Set on the knowledge class (`internal` if nothing is stated), then the source, then the document. Stricter is allowed, looser is refused.
    8. **Trust.** Everything that comes out of knowledge is untrusted, approved lessons included.
    9. **Words.** `search … for`, `from`, `baori knowledge:sync`, `baori make:knowledge`; `about` keeps its one meaning, the subject.
    10. **The closing block.** A read-only grant in the manifest; the same three layers as memory; the tenant stamp; one step kind `knowledge`; events `knowledge.searched` and `knowledge.synced`; a bookshelf on the living view; fakes where a folder is searched for real; sync that reads only what changed; an embedding model pinned per set; a simple driver on a wire contract `knowledge: 1`; a conformance suite; erasing a person reaches knowledge.

49. **The first helpdesk and CRM connectors (L1).** Ruled 12 Nov 2026, 11:31 to 11:41.
    1. Helpdesk: Zendesk first, then Intercom. "This should be built in a way I can add connectors easily."
    2. CRM: HubSpot first, GoHighLevel second, Perspective third as a lead source. Salesforce only when enterprise comes in.

50. **Hosted services in the OpenAI format, and Mistral (L2).** Ruled 12 Nov 2026, 11:44. One driver for any hosted service that speaks the OpenAI format, with Mistral as the first one tested and named. The address is declared in the connection, and a price per model is required (or zero for the business's own server).

51. **The L6 acceptance demos.** Ruled 12 Nov 2026, 14:06. The support triage example is told as one week in a small online shoe shop, so a small business sees something it can adopt at once: "it knows who is writing" (memory) and "it answers from the documents they already have" (knowledge). Behind each story sits a list of checks that code can verify, on fakes and live.

## A concept, not a numbered decision: the learning loop, and its learner Momo

Raised by the owner on 11 Nov 2026 and shaped over two days. Every run teaches something; a paid add-on agent turns that into lessons with evidence; a person always approves; knowledge and memory lessons take effect at approval and agent changes become tickets for developers. Nineteen fixed rules are ruled. The learner is called **Momo** (ruled 12 Nov 2026, 12:18; trademark check still to do). Nothing is built or scheduled. Full text in `docs/design/learning-loop.md`; the stress test and the competitor research are kept in the design project.

## What these decisions mean in practice

- **Two build runs follow:** the L4 contracts run, then the L6 drivers run. Their contents and "done when" lines are in section 10 of `docs/design/memory-and-knowledge.md`.
- **A prerequisite for the second run,** checked in this repository at `b2e9ce8` and again at `cf38129`: the runtime keeps runs in memory only and has no database dependency. The Postgres drivers need the durable store first.
- **What changes in `@baori/contract`:** grants for memory and knowledge in `agent.json`, two step kinds in `plan.json`, five events in `events.json`, two driver wire contracts, a passage format, trust per field on the run input, and a source ability in the connector contract. The change belongs to the build run.
- **Egret:** nothing in the Egret brief changes. Egret shows names, kinds, data classes, retention and counts, and never content.

## Open lines after the session

Settled: the shape of the L4 contracts, the helpdesk and CRM picks, the hosted OpenAI-format driver, and "memory and knowledge" in the missing pieces of decision 36.

Partly answered: GDPR retention and erasure (R2), answered for memory and knowledge, open for ordinary run records; who sets the data class on incoming data (decision 17), answered for input trust and for knowledge, open for webhooks; multi-tenancy, where the key is ready and the feature is not.

New: the trademark check for Momo; which file types the Google Drive source reads at launch and where SharePoint is tested; the starting numbers for shaping; the open questions in `docs/design/learning-loop.md`.

Left alone on the owner's word: the order of the launch items in the build order.
