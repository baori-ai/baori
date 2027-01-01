# Baori: the remaining build

**For:** the Baori repository (`baori-ai/baori`), the free and open framework. For the developer, for people and for AI builders.
**Written:** 17 November 2026, 16:00, by Claude with Haider.
**Checked against:** `baori-ai/baori` at `3c78e4e` (pull request 47 merged) and `baori-ai/egret` at `055d597`.
**Companion:** "Egret: the remaining build" (the paid platform). Where this document says "Egret F4" or "Egret E21", it means that item there.
**Replaces, as the build instruction for Baori:** "Baori design: runs, waiting, big work, storage and deployment (17 Nov 2026)" and the Baori parts of "Memory and knowledge: what is built, how it runs with Egret, what is left (17 Nov 2026)". Their decisions are carried over, corrected where the code says otherwise (section 4).
**Status in this repository:** saved on 17 November 2026 as the requirement for everything still to build before release. Nothing in it is built by the change that saved it; it is picked up in later sessions.

---

## 0. How to use this document (read first)

1. **Every decision here is final unless it is listed as open** (section 12). Build what it says. Do not redesign it.
2. **Every item has the same parts:** _Decision_ (what to build), _Why_ (the reason, so you can make small calls in the same spirit), _Today_ (what exists in the repository), _Done when_ (the check that closes it).
3. **If this document is silent on something, stop and ask Haider.** Do not guess, and do not fill a gap with a pattern from another framework.
4. **Never invent a provider fact.** Anything marked **VERIFY** must be checked against the provider's current documentation before that part is built, and the answer written into the repository's decisions file.
5. **Check the repository before building.** Where an item says **CHECK IN REPOSITORY**, read the code first and build only what is missing. "Not found" in this document means a search found nothing, which is weaker than proof.
6. **Use the words of section 3 exactly,** in code, documentation and screens. No synonyms.
7. **No em dashes** anywhere: code comments, documentation, generated text, screens.
8. **Marks used:** **Ruled** (Haider decided, with the time), **Proposed** (recommended, waits for Haider), **Builder choice** (you decide and record why), **VERIFY** (check a provider fact first).
9. **More code, less AI.** AI only where it is the logical choice. This is the governing principle of the whole project.
10. **Rules as scripts.** Both repositories are onboarded on Paqad. New rules this document creates are written as rule scripts, not as prose only.

---

## 1. The whole picture on one page

**Baori** is the free, open framework (MIT) for building production AI agents the way Laravel builds web apps. TypeScript for the developer, a Go guard underneath that holds keys, fences and budgets.

**Egret** is the paid platform (Laravel 13). It manages the infrastructure in the customer's own cloud from one screen. **"Your cloud is the source of truth; Egret manages around it"** (Haider, 17 Nov, 11:07).

**The line between them, in one sentence:** Baori can pause anywhere and run anywhere. Egret makes pauses cost nothing and wake on their own, at any scale, in the customer's own cloud.

| In Baori (free, open)                                               | In Egret (paid)                                                               |
| ------------------------------------------------------------------- | ----------------------------------------------------------------------------- |
| Durable steps, waiting, resume tickets, deadlines                   | Turning every pause into "stop the Lambda, wake on the ticket" automatically  |
| Page-by-page connectors with bookmarks; the two loop shapes         | Slicing big work into many Lambdas, the lane dial, budgets that pause and ask |
| The checkpoint mechanism and bookmarks                              | The serverless slice policy package                                           |
| The run database, run folder and index, the front desk interface    | Mapping them to the customer's cloud and keeping them clean                   |
| The driver contract and **all drivers**, AWS included (Ruled 14:45) | One-click access, the gate, many accounts, the screens, monitoring, billing   |
| Memory and knowledge, with all their rules                          | Setting them up in the cloud, showing names and counts, the erase action      |
| The learning hooks (free)                                           | Momo, the learner (paid). The Business Brain (paid)                           |
| `baori deploy --target aws`                                         | Doing all of it for you, safely, from one screen                              |

**Why this line:** developers must write agents correctly from day one, so those parts belong in the framework. Nobody is locked into Egret: a customer can leave and keep deploying with Baori alone. Egret sells the managed experience, the way Laravel Forge and Vapor sell experience on top of free Laravel.

**The honest edge of the free path (Ruled 14:45):** on the open AWS driver without Egret, parked waits, checkpoints and restarts all work. One unbroken stretch of work longer than 15 minutes needs Egret's slicing, or a server target.

### 1.1 The order of the remaining Baori build

| Phase | What                                                                                                                                                                                           | Section       |
| ----- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------- |
| A     | The store spike (and Baori's part of the Lambda spike)                                                                                                                                         | 5             |
| B     | The run engine for short processes: park, resume, tickets, deadlines, timers from outside, front desk, stop controls                                                                           | 6             |
| C     | Big work: pages, bookmarks, loop shapes, checkpoints, slice policy, run folder                                                                                                                 | 7             |
| D     | Memory and knowledge on the cloud                                                                                                                                                              | 8             |
| E     | Shipping: runtime image, signing, ship, deploy, driver contract, server and AWS drivers, live updates, callers                                                                                 | 9             |
| H     | The learning hooks, Momo and the Business Brain picture, built last, before launch, while the website is already live (Ruled 17 Nov, 15:41)                                                    | 10            |
| I     | AI First: contracts and one signing family, session one (create, case, draft view, local MCP, plugin, band, receipt), going live (release bundle, trust policy, source upload, server builder) | `ai-first.md` |
| (all) | Testing in three layers, set up from the start                                                                                                                                                 | 11            |

Phases B, C and D can overlap once A is done. **Phase E's first item (the runtime image) unblocks 17 Egret steps, so start it early** (section 9).

---

## 2. Principles

### 2.1 Baori

| #   | Principle                                                                                                                                         | Why                                                                                                 |
| --- | ------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------- |
| P1  | **A run can be long. A process never is.** On serverless targets no invocation runs long; the 15-minute Lambda limit is the hard ceiling          | Long processes fail late, cost while idle and hide problems. Short pieces are restartable and cheap |
| P2  | **Anything that waits, parks.** A run waiting for a model, a tool, a person or a webhook saves itself and stops; it wakes when the answer arrives | Paying a process to wait is waste; a parked run survives crashes and deploys                        |
| P3  | **The developer writes normal code and never handles scale.** No piece sizes, partitions or scale settings                                        | A developer tests on kilobytes and cannot know whether production brings terabytes                  |
| P4  | **The run database is the one source of truth.** Index files, front desk cards and screens are generated from it or moved into it                 | Two sources of truth always drift                                                                   |
| P5  | **Everything is recorded.** Every step has a start, an end, an outcome and an event                                                               | Runs must be explainable to people and replayable for tests                                         |
| P6  | **Free must be fully usable.** On one server everything works in one process, durably, with nothing to set up                                     | Adoption depends on an honest, complete free path                                                   |
| P7  | **Security is on by default and invisible.** Secrets and models never in images; signed images; signed entries                                    | Security that needs setup gets skipped                                                              |
| P8  | **Cloud agnostic by contract.** Every target is a driver behind one contract                                                                      | AWS is first, not only                                                                              |
| P9  | **No timer lives inside a process on a serverless target.** Every "later" is a wake from outside                                                  | Nothing runs between requests on Lambda (section 6, B9)                                             |

## 3. Words (use exactly these)

| Word                       | Meaning                                                                                                                             |
| -------------------------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| **Run**                    | One execution of an agent, from trigger to result. Seconds or days                                                                  |
| **Step**                   | One recorded unit of work inside a run (tool call, model call, decision, wait)                                                      |
| **Park**                   | A run saves itself and stops while it waits. Nothing runs while parked                                                              |
| **Resume ticket**          | A signed, one-time, expiring address that resumes a parked run when called                                                          |
| **Deadline**               | The latest time a parked step may stay parked before the run retries, asks a person or fails                                        |
| **Check-back reminder**    | A scheduled wake for a wait with no webhook                                                                                         |
| **Wake**                   | Any start of a process from outside: a request, a queue message, a schedule, a ticket                                               |
| **Quick tool / slow tool** | A tool that finishes in seconds (inline) or starts a job elsewhere (parks with a ticket)                                            |
| **Page**                   | One read from a source through a connector                                                                                          |
| **Bookmark**               | Where reading got to in a source                                                                                                    |
| **Checkpoint**             | A save of progress: bookmark, results so far, status                                                                                |
| **Slice**                  | One stretch of work inside one invocation. On Lambda at most about 13 minutes                                                       |
| **Lane**                   | One of several slices running at once on independent items                                                                          |
| **Slice policy**           | The rules for when a slice stops and how many lanes may run. Baori's default: one process, run to the end                           |
| **Run database**           | The database holding runs, steps, events, approvals, memory and knowledge. Postgres in production, the embedded SQLite file locally |
| **Run folder**             | One folder per run on the object store with everything the run produced                                                             |
| **Index**                  | `INDEX.md` in the run folder, generated from the run database                                                                       |
| **Front desk**             | A small, fast store for short-lived items that must not wake the run database                                                       |
| **Driver**                 | The code that implements the target contract for one kind of place                                                                  |
| **Target**                 | Where agents run: a server, or a cloud account and region                                                                           |
| **Guard**                  | Baori's Go runtime that keeps one run under control. Not the Business Brain                                                         |
| **Cloud account**          | One linked account at a cloud provider                                                                                              |
| **Location**               | One cloud account plus one region                                                                                                   |
| **Environment**            | A customer-named stage (development, staging, production, or their own) with a home location                                        |
| **Placement**              | Where one agent runs in one environment                                                                                             |
| **Connection**             | A named link to something outside (model, storage, CRM, MCP server), mapped per environment                                         |
| **Access template**        | The one-click AWS CloudFormation template that creates Egret's access role and the gate                                             |
| **Gate**                   | A small function in the customer's account that performs Egret's requests from a fixed allow-list                                   |
| **Front door**             | The customer's public entry for an environment: webhooks, callers, tickets, WebSockets                                              |
| **Egret settings**         | The Egret schema in the customer's Postgres                                                                                         |
| **Console**                | The runtime console in the customer's cloud (approvals, run pages, connection panes)                                                |
| **Slice policy package**   | Egret's serverless slice policy, added to the agent image at deploy                                                                 |
| **Sleep**                  | The only word on screen for hibernation. "Hibernate" stays in code                                                                  |
| **Memory key**             | The secret that seals personal fields in memory and run inputs (`BAORI_MEMORY_KEY` today)                                           |
| **Momo**                   | The paid learner agent                                                                                                              |
| **Brain**                  | The Business Brain: the picture of the business plus its six steps. Also "the base"                                                 |
| **Picture**                | What the Brain holds as data: every thing the business cares about and where it stands                                              |

**Retired words, do not use:** chunk, piece, wave, home database (say run database), hibernate (on screens).

Customers never see "location" or "placement" unless they open Advanced.

---

## 4. Where things stand today

### 4.1 Built in Baori (merged to `main`)

| Area                 | What exists                                                                                                                                                                                                                                                                                                                                                                               |
| -------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Framework            | Agents, flows, steps, tools, approvals, hand-overs, `within`, `tries`, `wait`, `onFailed`; entries for HTTP, MCP, schedules, signed webhooks, idempotency, rate limits; the living view; the CLI (`build`, `dev`, `doctor`, `explain`, `story`, `connect`, `key:*`, `entries:list`, `make:connector`, `make:memory`, `make:knowledge`, `knowledge:sync`, `subject:show`, `subject:erase`) |
| Guard                | Keys, fences, budgets, the Transport fence, sign-in for tools per end user, Slack and Teams approvals, run search, tracing (OTLP)                                                                                                                                                                                                                                                         |
| Store                | The guard's own tables on the embedded SQLite file (pure Go) or on Postgres (`pgx`), schema version 14, migrations forward on start. **No DBOS** (decision 39.3, reconciled during build)                                                                                                                                                                                                 |
| Memory and knowledge | All of L4 and L6 (section 8.1)                                                                                                                                                                                                                                                                                                                                                            |
| Models               | Anthropic, OpenAI, OpenAI-format services (Mistral named), local                                                                                                                                                                                                                                                                                                                          |
| Connectors           | Thirty packages, the conformance suite, community publishing                                                                                                                                                                                                                                                                                                                              |
| Examples             | `examples/acme-shop` (refund, the shoe shop triage), `examples/lead-follow-up`                                                                                                                                                                                                                                                                                                            |

### 4.2 Not in Baori yet (the facts the build starts from)

| Fact                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   | Where it matters                             |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | -------------------------------------------- |
| Built on 18 November 2026 (B1): a run found running at start is resumed from its record, no longer shown as **interrupted and not resumed**                                                                                                                                                                                                                                                                                                                                                            | Parking and resuming (B1)                    |
| The store speaks to Postgres only over a **direct connection**                                                                                                                                                                                                                                                                                                                                                                                                                                         | Lambda outside a VPC (B19)                   |
| Built on 18 November 2026 (B9a) and 19 November 2026 (B9): every timer, and a check-back reminder for a wait with no webhook, can be a wake from outside; **inside** stays the server default                                                                                                                                                                                                                                                                                                          | Nothing runs between requests on Lambda (B9) |
| The month spend is a **local file**, `.baori/spend.jsonl`                                                                                                                                                                                                                                                                                                                                                                                                                                              | Lambda has no lasting disk (B22)             |
| Built on 19 November 2026 (B23): every secret, the memory key included, is read by name with a 5-minute cache; **no secret store driver** yet                                                                                                                                                                                                                                                                                                                                                          | Secrets read by name (B23)                   |
| Built on 19 November 2026 (B10 and B2, in part): an AI step's waiting mode and the park threshold are compiled, and a wait over the threshold parks; **no model step parks on a callback yet** (corrected 28 November 2026: since change 01M7RG64VDNWGRMTKTKCM7GST9 an OpenAI model step in background mode parks and resumes on its callback; batch stays refused, and the Anthropic and compatible drivers keep no background mode, by their recorded rulings), and no run splits on time left       |                                              |
| Live updates are **server-sent events** (`runtime/internal/server/sse.go`); no Pusher or WebSocket driver                                                                                                                                                                                                                                                                                                                                                                                              | B24                                          |
| Built on 19 November 2026 (B13, B14, B15): the engine runs `each` and `reduce` with checkpoints and the slice policy                                                                                                                                                                                                                                                                                                                                                                                   | B13                                          |
| Built on 19 November 2026 (8.5): a knowledge sync is a run that reads its sources page by page from a bookmark and goes through one item per document in the loop driver with checkpoints, so a guard restart resumes it from its bookmark                                                                                                                                                                                                                                                             | A sync is a run (8.5)                        |
| Built on 18 November 2026 (B7): pause, stop and emergency stop in the runtime and its Console. Built on 19 November 2026 (B21, B5): the front desk on one server and first answer wins, early events held; the run folder (B20) and its retention (B22) on one server                                                                                                                                                                                                                                  | Phases B and C                               |
| Built on 19 November 2026 (B17): `baori test --scale`. Built since, in Phase E: the runtime image (E1), `baori build --image` (B26), signing (E2), `baori ship` and `baori deploy` (B27), the connector to Egret (E3) and sign-in from Egret (E4). Still missing on 25 November 2026: `baori create` (Phase I, item I5 of `ai-first.md`); `baori ship` posts to `/api/releases`, which Egret does not serve (replaced by `baori release`, I15); packages not yet on npm (the release pipeline is last) | Phase E and Phase I                          |
| Built on 19 November 2026 (Phase A LOCAL half, change 01M7TMSWRX4RQ608Q4CWD0DF6Q): a third store backend speaks the RDS Data API (hand-rolled SigV4 driver, Postgres dialect unchanged), all three A1 pass marks proven on Docker, and Baori's A2 part proven under the Lambda RIE locally. The real-AWS numbers against Aurora are still open                                                                                                                                                         | Phase A (section 5)                          |

### 4.3 Corrections to today's designs

| #   | The design said                                                                    | The code says                                                   | What changes                                                                                               |
| --- | ---------------------------------------------------------------------------------- | --------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| 1   | The runtime keeps runs in memory; the durable store (DBOS on Postgres) comes first | The durable store exists, without DBOS                          | The first spike tests **the existing store** on AWS (section 5). DBOS stays out unless the spike forces it |
| 2   | The run database holds runs, steps, events and approvals                           | It also holds memory and knowledge, repeat keys and rate limits | Memory and knowledge ride on the same spike and the same Data API work                                     |
| 3   | Nothing about timers                                                               | Three timers run inside the process                             | New item B9a                                                                                               |
| 4   | Nothing about the spend file                                                       | A local file                                                    | New item B22a                                                                                              |
| 5   | Egret's "Waiting on the framework" table                                           | A week out of date                                              | Egret updates it in the same pull request that changes Baori (Proposed, Egret EO8)                         |

---

## 5. Phase A: the two spikes

A1 is Baori's; A2 is run by Egret with Baori. Both are short, timeboxed experiments that decide how later phases are built. Write the results into each repository's decisions file.

### A1. The store spike (Baori)

- **Decision:** prove the existing store on AWS, with three pass marks (Ruled 15:05, adjusted to the code):
  1. a run parks, its process exits, and a **fresh process resumes it**, triggered from outside (a queue message, a ticket, a scheduler wake);
  2. the store works **over the RDS Data API** against Aurora Serverless v2, including the retry while the database resumes, **for every table: runs, approvals, memory records and knowledge passages**, including `vector` values (or the cast they need);
  3. **200 parallel slices** write checkpoints without errors.
- **If pass mark 2 fails:** agents go inside a VPC with a NAT gateway per location and use the direct `pgx` connection (Egret EO2). Record the monthly cost of that per location.
- **If pass mark 1 shows the engine cannot resume a run from its record:** fix the engine. DBOS is considered only if the engine cannot be made to resume.
- **VERIFY:** Data API limits that matter for the store (response size, statement time, transaction lifetime, supported types, `vector`), and how the "database resuming" error is reported.
- **Why:** every AWS decision depends on whether a Lambda outside a VPC can reach the run database. Testing on the real store, not a demo table, is the only honest test.
- **Today:** the LOCAL half is built and proven on Docker (change 01M7TMSWRX4RQ608Q4CWD0DF6Q, 19 November 2026). A third store backend speaks the RDS Data API beside the embedded and `pgx` backends, a hand-rolled `database/sql` driver over SigV4 reusing `runtime/internal/sigv4`, with the Postgres dialect and the shared migrations in `runtime/internal/store/sqlstore` unchanged. All three A1 pass marks pass locally against Postgres in Docker: pass mark 1 (two real OS processes, all three wake sources), pass mark 2 (Data API conformance over every table plus the resuming retry, against koxudaxi/local-data-api over a real pgvector container) and pass mark 3 (200 parallel slices, zero errors). The numbers are in `docs/decisions-during-build.md`. The real-AWS numbers against Aurora Serverless v2 are still open.
- **Done when:** the three pass marks have numbers in the decisions file, and Egret EO2 is answered. The local half is done; the real-AWS numbers (real Aurora resume timing, real Data API limits, cost per run, Egret EO2) are still open and listed in the decisions file with the exact sandbox test that settles each.

### A2. The Lambda spike (Egret, with Baori)

- **Decision:** one week (Ruled 15:05). Pass marks: cold wake under **3 seconds at p95**, under **1 second warm**; the approval page shell under 1 second on a phone; cost per typical run measured. Lambda stays unless AgentCore Runtime is clearly better.
- **Add:** a Baori agent is two processes today, the Go guard and the TypeScript worker. The spike measures **both starting inside one Lambda container image** (custom runtime bootstrap) and the cold wake of the pair. **VERIFY** the Lambda container image and bootstrap rules.
- **Why:** if guard and worker cannot start fast together, the whole AWS shape changes.
- **Today:** Baori's part of the LOCAL half is built and proven on Docker (change 01M7TMSWRX4RQ608Q4CWD0DF6Q, 19 November 2026). One Lambda container image on `public.ecr.aws/lambda/provided:al2023` (336 MB), whose custom runtime bootstrap starts the Go guard and the Node worker together, was run under the AWS Lambda Runtime Interface Emulator in Docker: both started and a run was answered. The start times recorded are LOCAL figures, not Lambda numbers.
- **Done when:** numbers are recorded and Haider confirms Lambda (or AgentCore). The local RIE proof is done; the real-AWS cold wake under 3 seconds at p95 and under 1 second warm are still open and listed in the decisions file with the exact sandbox test that settles each.

---

## 6. Phase B: Baori's run engine for short processes

### B1. Every step is durable and recorded

- **Decision:** every step is written to the run database with start, end, outcome, attempt and an event in the AG-UI stream, numbered with `seq`.
- **Why:** a recorded run can stop anywhere and continue anywhere; this makes parking, slicing and replay possible.
- **Today:** runs, steps and events are stored, and a run resumes from its record in a fresh guard process (change 01M7Q85NN9S2J65NVHKXS7M45C, grown with B3 and B8 by D-01M7Q85WRGSEKHJPMBXA7AZAMJ). Each run's lock takes a store lease of 30 seconds, renewed every 10 seconds while it is driven, so two guard processes on one store never drive one run; every guard start, serve and `guard wake` resumes a running run whose lease lapsed, and a write whose operation settled is never sent again. Acceptance test 1 passes as `TestAC114ARunParkedOnASlowToolIsFinishedByAFreshGuardProcessFromItsTicket`.
- **Done when:** acceptance test 1 (section 11.4) passes.

### B2. Where a run is split into separate invocations (Ruled 14:45)

- **Decision:** the runtime splits only (1) when a step waits outside for longer than the **park threshold**, (2) when steps run in parallel (each branch its own invocation), (3) when time left in the invocation runs low. Everything else continues in the same invocation.
- **Park threshold:** 30 seconds by default (config `baori.park_threshold_seconds`).
- **The developer never chooses splits.**
- **Why:** each new invocation costs time, more when cold. Splitting only where it pays keeps runs fast and invocations short.
- **Today (change 01M7RG64VDNWGRMTKTKCM7GST9):** `baori.config.ts` takes `parkThresholdSeconds`, a positive whole number of seconds (a bad one stops the build with `config-bad-park-threshold`), and `plan.json` carries it as `parkThreshold`, 30 when it says nothing. The split decision is one function, `runtime/internal/engine/split`, with three reasons and no option a step, flow or config can set. Rule 1 is built: a wait longer than the threshold parks on its end, a one-time deadline wake resumes it in any guard process, and a wait up to the threshold still sleeps inline. Rule 2 stays one process on a server, pinned by a test, and each branch in its own invocation is debt TD-01M7RJKX75YT0FHAH0CJG0KV90 for the Lambda driver. Rule 3 is built: `guard wake --time-left <duration>` gives the invocation's end, and between two top-level steps a run with under 60 seconds left stays running, lets its lease go and arms a one-time `continue-` wake, so the next invocation resumes it from its record; a server has no end and never splits for time.
- **28 November 2026 (change 01M8H38H04P9R43F3F1S7BHCNW, rulings OQ10 and OQ11):** reason (3) now reaches groups: a parallel group, a forEach or a sub-agent splits for time at a child boundary with under 60 seconds left, only when no child is in flight; its finished children are saved before the lease is freed and `continue-<run>-<unix>` is armed, and the resume never reruns them (`runtime/internal/engine/groupsplit`). Reason (2) stays open by ruling: parallel branches still run in one invocation, as fan-out and join would raise the customer's Lambda and store cost while group splits bound time (TD-01M7RJKX75YT0FHAH0CJG0KV90).
- **Today (change 01MB37BD0HW1KNX762YG2NNEKX, 31 December 2026):** a run that parks carries a closed reason code beside its sentence (`TestAC67EveryPlaceThatParksARunCarriesAClosedCodeBesideItsSentence`). Three ways now end or continue a run parked at its budget: raise, finish the parked step and then end, or stop. A finish is refused when the worst case of the step does not fit under the most the author allowed (`TestAC63AFinishWhoseWorstCaseIsAboveTheMostIsRefusedAndTheRunStaysParked`). A run that failed is not taken up again: that comes after launch (TD-01MB4TND5DDMC2RESB7JJP7ZAB).

### B3. Quick and slow tools

- **Decision:** a tool declares `quick` (default) or `slow`. A slow tool starts its job elsewhere, gets a resume ticket, and the run parks.
- **No build check refuses long steps** (Ruled 13:01).
- **Why:** only the developer knows whether a tool starts an outside job. Refusing builds on guesses breaks legitimate agents.
- **Today (D-01M7Q8MN8KGC4SSQXW7TCZ3NQG):** a slow tool declares `readonly slow = true`; its step's ticket stays open 1 hour by default, and `.withinHours(n)` or `.withinMinutes(n)` on its flow line change that (a within verb on a quick tool or a code step is refused at build). Its `run(input, { ticket })` gets `ticket.url` and `ticket.deadline`, starts the outside job and returns nothing, and the run parks; a slow tool that returns a value ends without parking. A slow tool may be a write, whose operation settles when the job started (D-01M7Q9FB73RMCTPKHSGCHXTHJ1). With no within on its line the ticket takes `deadlines.slowTool` of `baori.config.ts` (B4).

### B4. Deadlines on every parked step (Ruled 14:45, numbers 15:05)

| Kind of wait                    | Default deadline                                                       |
| ------------------------------- | ---------------------------------------------------------------------- |
| Model call, callback mode       | 30 minutes                                                             |
| Model call, batch mode          | 24 hours                                                               |
| Slow tool or outside job        | 1 hour                                                                 |
| Webhook from an outside service | 24 hours                                                               |
| Person's approval               | 7 days; reminders on day 1 and day 3; escalation to the owner on day 5 |

- When a deadline passes, the run retries, asks a person or fails clearly, as the step declares. All values are config, changeable per step.
- **Why:** a lost webhook or failed provider must never leave a run hanging.
- **Today (change 01M7QMPE7T95E5BDSNV88HZCXK):** built for slow tools and approvals. `baori.config.ts` takes a `deadlines` block (`modelCallback`, `modelBatch`, `slowTool`, `webhook`, `approval`) of durations such as `30m`, `24h` or `7d`; a bad one stops the build with `config-bad-deadline`. An approval that declares no timing takes 7 days, reminders on day 1 and day 3 and escalation on day 5 to `owner.person`, or no escalation without one, and the build prints a notice line on stderr saying so; its title ends "within 7 days". The second reminder is `remindAgainAfter` in `plan.json` and `agent.yaml`. A slow tool's ticket deadline arms a wake, `deadline-<run>-<path>-<attempt>`, that fires 10 seconds after it, and the daily sweep catches any it missed under the same 10 second grace, so an answer accepted in the last seconds before the deadline wins: the step fails as expired, and the line's own verbs retry it, hand it over or fail the run with `ticket_expired`. The model callback deadline is compiled into `plan.json` as `modelCallback`; the model batch and webhook kinds are checked config only.
- **28 November 2026 (change 01M8H38H04P9R43F3F1S7BHCNW, ruling OQ12):** `waitFor` deadlines stay open until the TS compiler emits `waitFor`; `deadlines.webhook` and `deadlines.modelBatch` stay checked config (batch is refused at build). The future acceptance (a late callback refused 409 or 410, one conditional update settles expiry against arrival) is kept in TD-01M8H7NN1E62X717H6YKCB8982.

### B5. First answer wins

- **Decision:** each parked step has a unique id. An answer arriving twice is handled once. An answer arriving before parking finishes is held and applied after (never lost, never applied twice).
- **Why:** webhooks are delivered at least once, and networks race.
- **Today:** built on 19 November 2026 (change 01M7RG64VDNWGRMTKTKCM7GST9). Each parked step attempt has one id of run, path and attempt. A repeat ticket answer is answered from its ticket check on the front desk, a different one is refused with 409 already answered, and an answer posted before the park is held and applied once after it. An event addressed to one run before its waitFor step parks is held in the run database's ticket answers, at most 8 distinct per step, and taken once when the step parks; a broadcast event is never held, and held events of an ended run are deleted in batches.

### B6. Actions inside loops are never done twice (Ruled 13:45)

- **Decision:** every outside action inside a loop carries an **action id** of run, loop and item key, and goes through the guard's exactly-once rules (the existing T02 rule).
- **Why:** after a crash up to a minute of items runs again. Reading twice is harmless; writing twice is not.
- **Today:** built on 19 November 2026 (change 01M7SDBKYCKCMDCRE2N459BAF0): a write inside a loop takes its operation id from a digest of the run and its step path, which holds the loop path, the item key and the inner step path, so an item that runs again after a crash meets its own operation. A done one gives the answer it kept and sends nothing; one sent with no answer goes through the unknown-write rules, a same-id retry where the tool declares one, else a person. The answer is kept on the operation and erased with the run's content. Acceptance test 6 passes on the embedded file as `TestAC33AC4ACrashMidBatchInALoopOnTheEmbeddedFileCreatesNoOutsideRecordTwice`, and the kept answer is case 44 of the store suite, which every backend, Postgres included, passes.
- **Today (change 01MB37BD0HW1KNX762YG2NNEKX, 31 December 2026):** a done write keeps its whole answer, so a run that comes back after a crash meets it and sends nothing (`TestAWriteDoneBeforeACrashIsSentOnceAndItsRunCompletes`). A write whose answer was lost is asked about through the `reconcile` of its tool where one is written, and parks the run otherwise (`TestALostAnswerTheToolFindsDoneCompletesTheRunWithOneSend`). Limits: a live connector write passes no worker and parks without that question, and a write done under an old random id right before the upgrade is not found after it. A guard that dies after a person settled a write and before the step was saved leaves the run parked.

### B7. Pause, stop and emergency stop (Ruled 14:42)

| Action             | New runs         | Running work                 | Parked runs              | Schedules                 | Tickets that arrive             |
| ------------------ | ---------------- | ---------------------------- | ------------------------ | ------------------------- | ------------------------------- |
| **Pause**          | Queued for later | Finishes                     | Keep waiting             | Skipped, shown as skipped | Accepted; resumes after unpause |
| **Stop**           | Refused          | Stops at the next checkpoint | Cancelled, with a reason | Off                       | Refused                         |
| **Emergency stop** | Refused at once  | Stops at the next checkpoint | Held, not cancelled      | Off                       | Held                            |

- All three work from the runtime's own console with Egret unreachable, and every one is recorded. The same table, word for word, in Egret.
- **Why:** predictable controls, and words that mean the same thing everywhere.
- **Today (change 01M7R0TJ9CGP5QA38110CP75Q6):** built on the runtime side and its Console. One control state for every agent on the store, recorded in the run database (schema version 10), with the table as data in `packages/contract/schema/controls.json`. Pause stores a new run as `queued` and skips a schedule time as a `skipped` run; Stop refuses new runs with 503 and ends running and parked runs `stopped` at the next checkpoint; Emergency stop refuses at once and holds running and parked runs as `held` with their deadlines frozen and their ticket and approval answers kept until release. `GET` and `POST /api/controls`, `guard controls` and the Console banner, buttons, confirmation and release screen all show the same words. Still to build: the same table in Egret.
- **Today (change 01MB37BD0HW1KNX762YG2NNEKX, 31 December 2026):** an emergency stop on AWS raises the flag first and then lowers the function to 10 copies plus 8 for each run still running, so the console stays reachable (`TestAC86TheRuntimeImageRaisesAndReleasesAStopAndWakesItsDatabase`, on the emulator). Each half that failed is named, and releasing puts the earlier cap back first. Egret's gate key may raise a stop and never release one (`TestAC89EgretsKeyAsksForAReleaseAndIsNotAllowed`). Not proved: that a real account accepts the cap, and a console held at 10 copies under load.

### B8. Resume tickets (Ruled 12:11 to 14:23)

- **Decision:** a one-time address on the **customer's own front door** (never Egret's), carrying run, step and attempt, signed, expiring at the step's deadline.
- **Developer shape** (open item O1, ruled by D-01M7Q8MN8KGC4SSQXW7TCZ3NQG; `run.ticket()` and `await ticket` are dropped, as a half-run function cannot continue in a fresh process):

```ts
export class VerifyIdentity extends Tool {
  override readonly slow = true
  override async run(input, { ticket }) {
    await provider.startJob({ input, callbackUrl: ticket.url }) // returns nothing: the run parks
  }
}
```

- Whatever arrives on a ticket is **untrusted input** (trust per field, ruling A of the L4 contracts). A known provider's own signature is checked too. The full ticket address is never logged.
- **Why:** send the request with a webhook, shut down, wake on the callback. It works for models, tools, research, other agents and people.
- **Today:** the ticket is `POST /tickets/<token>` on the front door (`--console`), signed with a key derived from the run input root, carrying run, step, attempt and deadline. It needs no key; its rate limit (60 a minute per caller address) is spent before the token is read. A bad token answers a bare 404, a passed deadline 410 `ticket_expired`, a body over 1 MiB 413, a body the tool's output schema refuses 422 with field paths only. The first accepted answer is kept and becomes the step output marked untrusted; a second answers 200 `already_received`, and an answer posted before the park is held and applied once after it, in any guard process. Logs carry run, step, attempt and outcome, never the token. The ticket answers 410 from its deadline on; 10 seconds later the deadline wake fails the step, and the line retries, hands over or fails the run as it declares (B4).

### B9. Check-back reminders

- **Decision:** a wait with no webhook sets a reminder. A small invocation wakes, checks, and resumes the run or sets the next reminder. Reminders delete themselves after firing.
- **Today:** built on 19 November 2026 (change 01M7RG64VDNWGRMTKTKCM7GST9). A slow tool declares `checkBack` (at least 1 minute) and a `check(input, { ticket })`; the parked step keeps its next reminder time, and a one-time `checkback-` wake, which deletes itself after firing, reads that step alone by its key, asks the check, and gives a finished job as the ticket's answer through first answer wins or arms exactly one next reminder before the deadline. The run page and status card show the run waiting with its next reminder time.

### B9a. Every timer becomes a wake from outside (new)

- **Decision:** on a serverless target no loop or sleep runs inside the process. Three existing timers become wakes through a **wake scheduler interface** the driver implements:
  1. approval expiry, reminders and escalation (today `engine/expiry.go`, a sweep every second);
  2. agent schedules (today `runtime/internal/scheduler`);
  3. scheduled knowledge syncs (today `runtime/internal/knowledge/syncs`).
- On a server the default implementation keeps today's in-process loop. On AWS it is EventBridge Scheduler: one-time schedules for reminders, deadlines and check-backs (deleting themselves after firing), repeating schedules for agent schedules and syncs.
- **Why:** P9. A Lambda that is not running cannot sweep. Without this, approvals never expire and schedules never fire on AWS.
- **Done when:** with the server process stopped, each of the three fires correctly from the scheduler in the layer 2 emulator.
- **Status (18 November 2026):** built as `guard serve --wakes eventbridge` and `guard wake` (`internal/wakes`, `internal/wakes/eventbridge`), proven with serve stopped in `test/wake-acceptance.test.ts`. The proof in the layer 2 emulator is deferred to TD-01M7Q563087HZDPZGJWHX7WNF8. See the guard command, section Wakes from outside.
- **Status (21 November 2026):** the layer 2 proof is done: with the runtime process stopped, an approval expiry, an agent schedule and a sync each fire from EventBridge Scheduler on Floci (`TestB9aWakesFireWithProcessStopped`), closing TD-01M7Q563087HZDPZGJWHX7WNF8.

### B10. Model calls are steps with a waiting mode

- **Decision:** three modes: **live** (streams inside the invocation; when a person reads as it comes, or the provider has no callbacks), **callback** (the provider's background mode with a resume ticket as webhook; the run parks), **batch** (parked with cost decisions: build the mode switch, not batch itself).
- The runtime picks; the developer can override; a mode that would break a live conversation is refused.
- **Why:** no process pays to wait for a model.
- **Today (change 01M7RG64VDNWGRMTKTKCM7GST9):** an AI step may declare `readonly mode = 'live' | 'callback' | 'batch'`, compiled onto the step in `plan.json`; `batch` stops the build with `model-mode-batch-not-built`, and `callback` on a step whose output is public stops it with `model-mode-breaks-live`. `plan.json` carries `modelCallback`, 30m by default. The waiting-mode switch is one pure function, `runtime/internal/engine/modelmode`, that never picks batch. Model drivers gain an optional `models.Background` (start, fetch and cancel a background call); the OpenAI driver has it on the Responses API, with Standard Webhooks signature checks, and Anthropic and compatible stay live only. A quiet AI step on a driver with a background mode parks on its call: it reserves its worst cost, keeps the response id on the parked step and waits under `modelCallback` with a check-back every 5 minutes. The guard takes each model connection's webhook at `POST /callbacks/models/<connection>`, signed with `<CONNECTION>_WEBHOOK_SECRET` read through the secrets reader and de-duplicated on the front desk for 72 hours; the webhook and the check-back both fetch the response by its id and answer the step through first answer wins, which settles the priced cost. A passed deadline retries, hands over or fails the step as its line declares, Stop cancels the response and clears the reminder, and a run with a caller waiting runs its AI steps live. The `model.mode` event records a callback park, or why a step that could park runs live.

### B21. The front desk (Ruled 15:04 to 15:06)

- **Decision:** a small interface for short-lived items that must not wake the run database. Two rules: (1) **never the only copy for long** (notes in, moved into the run database then removed; cards out, copied from it and replaceable; the run database wins on disagreement); (2) **every item expires**, readers ignore expired items.
- Uses: approval copies, run status cards, ticket checks and "first answer wins", webhook de-duplication, WebSocket connections, wake caps and rate limits, short answers for waiting callers.
- **Never on the front desk: memory or knowledge,** not even as read copies (Ruled M2, 15:41).
- On one server: a table in the same store. On AWS: DynamoDB.

```ts
interface FrontDesk {
  put(
    key: string,
    item: object,
    opts: { expiresAt: Date; onlyIfAbsent?: boolean },
  ): Promise<'written' | 'exists'>
  get(key: string): Promise<object | null> // null for expired items
  delete(key: string): Promise<void>
  increment(key: string, by: number, opts: { expiresAt: Date }): Promise<number>
}
```

- **Today:** built on 19 November 2026 (change 01M7RG64VDNWGRMTKTKCM7GST9): the front desk interface in `runtime/internal/store/frontdesk` with a closed list of item kinds, raw JSON values up to 64 KiB and an expiry on every item; one backend per one-server store (the `front_desk` table of schema version 11 on the embedded file and Postgres, a desk in the process on `--store memory`) held by one conformance suite. Wake claims, idempotency repeats and webhook de-duplication live on it, rate limits are fixed-window counters on it, and callers who wait read run status cards from it. The DynamoDB desk is Phase E. Built on 22 November 2026: the DynamoDB desk on AWS passes the same suite on the emulator; every desk refuses a key with an empty tenant, the guard scopes wake claims, repeats and status cards under the run's tenant (`runs.tenant` of schema version 14, `BAORI_TENANT`, default "default"), and an item past its expiry that DynamoDB has not swept reads as absent (`TestExpiredButUnsweptItemsAreAbsent`, `TestOnAWSDeskItemsCarryTheRunTenant`).

### B22a. The month spend moves into the run database (new)

- **Decision:** the month spend (today `.baori/spend.jsonl`, a locked local file) becomes a table in the run database on every store, with the same rules.
- **Why:** Lambda has no lasting disk, and many Lambdas spend at once. A file cannot hold a budget across them.
- **Done when:** 200 parallel runs against one month budget never overspend, on Postgres and on the embedded file.
- **Status (18 November 2026):** built as schema version 8 (`internal/store/sqlstore/spendtable`), proven by AC-65 to AC-70 in `test/month-spend-acceptance.test.ts`. See the store instructions, section Month spend.

### B23. Secrets

- **Decision:** secrets are read through Baori by name with a **5-minute cache**, never baked into images or the environment at build time. The **memory key** is one of them (section 8.3).
- **Why:** a rotation takes effect without a redeploy.
- **Today:** built on 19 November 2026 (change 01M7RG64VDNWGRMTKTKCM7GST9). `runtime/internal/secrets` reads every secret the guard uses by name, from the `--secrets` folder (or `BAORI_SECRETS_DIR`) before the environment, cached 5 minutes on the guard's clock; model clients and the memory, run input and ticket keys read it on use, so a rotation lands within 5 minutes with no restart. `BAORI_MEMORY_KEY_PREVIOUS` opens what was sealed or signed under the old memory key. A secret that stops being readable keeps its last value one more 5 minutes, then is refused naming it. No value reaches a log, an error, an event or the audit. Acceptance test 11 passes in `test/secrets-acceptance.test.ts`.
- **Today (change 01MB37BD0HW1KNX762YG2NNEKX, 31 December 2026):** a running guard seals new personal fields under a rotated memory key within 5 minutes, with no restart (`TestAC139TwoRunningGuardsSealUnderARotatedMemoryKeyWithNoRestart`). The digests of a person stay on the key the guard started with.

---

## 7. Phase C: Baori's big work

### B11. Connectors read page by page with a bookmark (Ruled 13:01)

- Every source is read through connectors, page by page, with a bookmark (a position inside a large file). **The developer never sees pages.** On one server the loop goes through all pages in one process.
- **Why:** the same code handles kilobytes and terabytes (Laravel's `chunkById`, for every source).
- **Today:** built on 19 November 2026 (change 01M7SDBKYCKCMDCRE2N459BAF0): one bookmarked reader in `runtime/internal/connector/pages` gives the next page and the bookmark after it, and the knowledge connection source reads through it. A package's read tool may declare a `pages` block (`cursor`, `next`, `items`, optional `id`, `done`, `size`), checked at build and kept in the tool table. A flow goes through a connector read tool with `.each('<id>', tool('<connection>/<tool>'), ...)` or `.reduce(...)`; the guard reads it page by page into the loop, keyed by the far side's record id, keeps the bookmark in the loop's checkpoint, and when the far side refuses an old bookmark reads again from the start, leaves out the items already handled and records `loop.restarted`. Pages are declared on Airtable, Google Drive, Google Workspace, Notion and SharePoint; the packages whose description pages by a page number or an offset with no next bookmark in the answer stay one page.

### B12. Search, or read everything (Ruled 13:15)

- Connectors offer both. A question searches (the knowledge index, or the source's own search) and reads only what matched. Reading everything happens at indexing time and for changes.
- **Why:** a chatbot must never read a whole codebase per question.
- **Today:** built on 19 November 2026 (change 01M7SDBKYCKCMDCRE2N459BAF0): a package's source ability may declare a `search` block (`tool`, `query`, `items`, `id`, optional `location` and a `template` for a query language), checked at build to name a read tool and an input field of it. Google Drive searches through `list-files` with `fullText contains '{query}' and trashed = false`; Notion through `search-pages`, Notion's search, which matches page titles only. A `Knowledge` class sets `search = 'source'` to be asked there; the knowledge index stays the default. A question then calls each connection source's search on a live guard (`runtime/internal/knowledge/atsource`), reads only the documents it matched, at most 10 a source, and cuts, ranks and fills them into the 2 KB budget as the index does; `knowledge.searched` says `search: source` and how many documents were read. Reading everything stays the sync. SharePoint's search is left out (TD-01M7SPH5Z51RBBJM3D516VZR2N).

### B13. Two loop shapes (Ruled 13:15)

- **For each:** every item its own result, no item looks at another; may run in parallel lanes.
- **Go through, carrying something along:** runs in order, one lane.
- **Anything unclear or custom counts as in order.** Working names `each` and `reduce` (O1). Read-ahead of pages is allowed for in-order work.
- **Why:** the developer always knows whether item two depends on item one, even when the scale is unknown.
- **Today:** built on 19 November 2026 (change 01M7SDBKYCKCMDCRE2N459BAF0): `.each(id, list, body)` and `.reduce(id, list, start, body)` on the flow, compiled into `each` and `reduce` plan steps, and run by the guard. A for each loop runs up to 4 items at once on one server and keeps its results in list order; a reduce runs one item at a time, carrying the value along. Items are keyed by `.keyedBy('<field>')`, else by their position.

### B14. Checkpoints and bookmarks are Baori's (Ruled 13:45)

- A long job on one server that crashes on day two continues from the last checkpoint. Checkpoints are written in small batches, never per item.
- **Today:** built on 19 November 2026 (change 01M7SDBKYCKCMDCRE2N459BAF0): the checkpoint book in `runtime/internal/store/checkpoints`, held by one conformance suite, kept in two tables of schema version 12 on the embedded file and Postgres and in the process on `--store memory`. A loop writes its checkpoint (bookmark, carried value, count) with its batch of item results in one transaction every 500 items or 60 seconds, whichever comes first, and at its end; a run found running in a fresh guard process goes on from the last checkpoint, and a long loop hands over to the next invocation at a checkpoint. Acceptance test 7 passes as `TestAC4AC1ATwoDayLoopOnTheEmbeddedFileContinuesFromItsLastCheckpointAfterTheGuardIsKilled`.

### B15. The slice policy interface (Ruled 13:45)

```ts
interface SlicePolicy {
  shouldHandOver(ctx: { elapsedMs: number; timeLeftMs: number; sinceCheckpointMs: number }): boolean
  checkpointEveryMs(): number
  lanesAllowed(ctx: { loop: LoopRef; signals: LaneSignals }): number // 1 for in-order loops, always
}
```

- Baori's default: one process, run to the end. Egret's serverless package is separate and **not part of Baori** (Egret E21).
- **Today:** built on 19 November 2026 (change 01M7SDBKYCKCMDCRE2N459BAF0): the interface in `runtime/internal/engine/slice` with the default policy, one process run to the end, which hands over only when an invocation with an end runs low, sets a checkpoint every 60 seconds and gives a for each loop 4 lanes, never more than the items left. An in-order loop gets one lane whatever a policy says. `baori.config.ts` takes `profile: 'test-fast'` (ceiling 60 s, slices 45 s, checkpoint every 5 s, park threshold 2 s), compiled into `plan.json`. Another policy plugs in through `engine.Options.Slices`; the guard sets none. The guard's `--lanes` runs every for each loop in order or with its lanes started in a shuffled order, and `--page-size` caps every page a loop reads; the scale test (B17) runs with both.
- **Today (change 01MB37BD0HW1KNX762YG2NNEKX, 31 December 2026):** the runtime image carries a slice policy file with the lanes, the checkpoint and the slice of its host, and serve and wake both read it (`TestAC57ServeAndWakeReadTheOneSlicePolicyOfTheImage`). So the guard now sets a policy, and "the guard sets none" above is true of the time before this change. The lanes of a loop are asked again before every page and halve after a 429 or on a short store pool (`TestAC59A429OnPageOneGivesTwoThreeAndFourLanesAndTheResultsAndCheckpointsOfAOneLaneRun`). What was learned is kept in one process only.

### B16. Research is rounds of fan-out and join (Ruled 12:36)

- A question becomes small questions as parallel steps; a join decides another round or the answer. Every branch has a deadline; failed branches leave named gaps; a budget caps branches and rounds.
- **Today:** built on 19 November 2026 (change 01M7SDBKYCKCMDCRE2N459BAF0): `.research('<id>', { question, split, branch, join, rounds, branches, branchWithin })` on the flow, compiled into a `research` plan step (D-01M7SQBF6V04TYMPGRJFY1VE2B), whose caps the build checks (`research-bad-caps`). The guard runs it in rounds (`runtime/internal/engine/research`): the split gives small questions, each a branch run in lanes through the loop driver under its deadline, and a branch that fails or passes it leaves a named gap, its question and the reason, given to the join with every answer. The join answers, or asks another round with `again: true`. The rounds cap, the branches cap over every round, or a spent budget ends it with the answer so far and its gaps; the custom event `research.round` records each round. A failed split or join fails the step. Proofs in `test/research-acceptance.test.ts`.

### B17. The scale test (Ruled 13:01, extended 13:45 and 14:23)

- `baori test` gets a scale mode: tiny pages so kilobytes pass many checkpoints; forced restarts mid-batch that fail on any repeated action; "for each" loops shuffled and parallel, failing if results differ; ticket answers delivered early and twice; a warning (only) for reads outside connectors.
- **Marketplace agents must pass it to be listed.**
- **Today:** built on 19 November 2026 (change 01M7SDBKYCKCMDCRE2N459BAF0): `baori test --scale` (D-01M7SRYD0EPEVCTNK33ZSWFKMG) builds the project and runs each agent of `scale/<agent>.json` through `guard scale` on its fakes under the `test-fast` profile with pages of 2 items (`--page-size`): in order, shuffled in lanes (`--lanes shuffled`, failing on a hidden dependency and naming the loop), and killed mid-batch, held right after a loop keeps its first checkpoint with items still to go, then started again (failing on any action sent twice, naming it; acceptance 6 and 7 are skipped with a reason when no loop reaches such a checkpoint, and 6 also when no outside action was sent before the kill). Ticket answers are given early, as the ticket is made, and twice (failing on a lost early answer); a loop whose items do not come from a connector read tool, its list made by a code step, given in the run input or held elsewhere in the context, warns naming the loop and what it reads, and a step that ran near its ceiling warns apart, naming the step without claiming a read (D-01M7SZPEGN9WYMFJS0EA4SM2QQ); a warning never fails the test. It reports acceptance tests 4, 5, 6, 7, 8, 16 and 20 as pass, fail or skipped with a reason, lists 13 and 19 as needing more than one server, and exits non-zero when any fails; a plain `baori test` is refused with a sentence naming `--scale`. CI runs acceptance 4 with 200 items, within one checkpoint batch, so that run reports 6 and 7 skipped; the honest agent test runs 520 items and is killed mid-batch after its outside actions; `BAORI_SCALE_ITEMS=10000` the full one (`test/scale-acceptance.test.ts`). The full run, measured on 19 November 2026 on one server, did not finish within 300 seconds (NFR-4): it was stopped after 2,927 seconds, as every item's worker call carries the whole run context and the time grows with the square of the items (TD-01M7SXQT2PFBD1QXCE230HNHQR). Left out: the marketplace listing gate waits for the marketplace.

### B18. Heavy work outside the connectors

- Cannot be sliced, still runs within the ceiling, emits a clear event near the ceiling. **Never a build failure.**
- **Today:** built on 19 November 2026 (change 01M7SDBKYCKCMDCRE2N459BAF0): a code step still running 80 percent of the way to its ceiling, the earlier of the invocation's end (`guard wake --time-left`) and the time profile's ceiling after the stretch began, emits the custom event `work.near_ceiling` once per attempt, naming the step, the attempt and the milliseconds left. It never fails the run or a build, and a server with no profile has no ceiling, so it never emits it.

### B20. The run folder and its index (Ruled 14:45)

- One folder per run on the object store (`runs/<run-id>/`), sorted by step. Business disks (SharePoint, Drive) are never used for run folders.
- **Today:** built on 19 November 2026 (change 01M7SDBKYCKCMDCRE2N459BAF0): the run folder seam in `runtime/internal/runfolder` (`Put`, `Get`, `List`, `Remove`, `RemoveRun`, under `runs/<run-id>/` only, a path that would leave it refused) with a local backend on one server, through `os.Root`, and one in the process for `--store memory`. The guard keeps the folders under `--run-folders`, by default `runs/` beside the store file, and at every step end, checkpoint and status change rewrites them from the run database: loop item results in files of one batch of 500 under the loop's folder, a step output over 64 KiB in its own file under its step's folder, both sealed whole under the run input key when the store seals, and `INDEX.md`: a header with the goal, where the run stands and what is open, a line per step result sorted by step and linked to its file, and a step over 200 items in its own index, with the top index capped at 200 lines. A file the record no longer gives is removed. The agent keeps its own `NOTES.md` through `PUT /api/runs/<id>/notes`, linked from the index. Every value the secrets reader read, a rotated one included, is replaced by `[secret withheld]` before any file is written, so no secret reaches the folder (acceptance 8, `test/run-folder-acceptance.test.ts`). Retention and erasure of the folder are B22.
- `INDEX.md` is **generated from the run database** at every checkpoint and step end: per item what it is, which step made it, status, size, a one-line summary, path; a short header with the goal, where the run stands, what is open. Big runs: one index per step folder plus a capped top index. The agent may keep its own `NOTES.md`.
- Files follow the run's data class, encryption and retention. **Secrets are never written to the folder.**
- **Why:** a model reads the map first and opens only what it needs.

### B22. Retention, cleanup and erasure (Ruled 13:26)

- Working files are removed **14 days** after the run finishes by default (config). Failed or parked runs keep theirs until resolved plus the same period. Record, index and notes follow the run record's retention.
- Server: Baori's scheduler cleans up. Cloud: the driver turns it into the cloud's lifecycle rule.
- **Erasure** removes a person's data across run records, run folders, index lines, front desk items, memory and knowledge, by object.
- **Today:** built on 19 November 2026 (change 01M7SDBKYCKCMDCRE2N459BAF0): `runFolderDays` in `baori.config.ts` (14 when absent) is kept in `plan.json`; the daily sweep wake removes a resolved run's working files once that period has passed since it ended, a failed or parked run's only after it is resolved, `INDEX.md` and `NOTES.md` kept with the run record (`runtime/internal/runfolder/retention`). `subject:erase` reaches memory, knowledge, run records, the status card and approval copy on the front desk, and now each tagged run's folder: `NOTES.md` and every working file the erased record no longer gives are removed and `INDEX.md` is written again from the erased record, so no line names the person and none returns when the index is built again; the report counts the files. A run still going is erased at its end: the report lists it under `pending`, its folder keeps `ERASE-PENDING.json` with who asked and when, and the guard erases its record, loop checkpoints and folder once its status ends (acceptance 10, `runtime/internal/subjects/erase_folders_test.go`). Should that status change miss it, by a crash or a failed write, the guard's start and the daily sweep finish the waiting erasure of every ended run, the sweep before it removes any file; the sweep never removes `ERASE-PENDING.json`, and in a folder it emptied it leaves `SWEPT.json` with the time, so a later rewrite of that folder writes its indexes only, never its working files again. Left out: ticket checks and short answers on the front desk (TD-01M7SPTS2H19VBTB82ZB636FMC); the cloud lifecycle rule waits for the cloud drivers.
- **Today (change 01MB37BD0HW1KNX762YG2NNEKX, 31 December 2026):** on AWS a location gate sets how long run folders are kept, 14 to 30 days, and the longer of it and the plan counts (`TestAC99TheGatesDaysAreKeptInTheStoreAndReadByTheDailySweepOnLambda`). The daily sweep is the only thing that deletes. The rule in the bucket drops unfinished uploads and moves `runs/` to cheaper storage; nothing expires there, and today the run folders of a function are on its own disk, so the number changes nothing in the bucket.

---

## 8. Phase D: memory and knowledge on the cloud

### 8.1 What is built (do not rebuild)

| Memory                                                                                          | Knowledge                                                                                                               |
| ----------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| `Memory` class, Zod shape, `recall … about`, `remember … with`, `increment`, `append`, `forget` | `Knowledge` class, `from` one source or a list, `search … for`, optional `about`                                        |
| Exact lookup, zero tokens; shapes only grow; 2 KB cap refused never cut                         | Folder, Google Drive, Notion, SharePoint (SharePoint on fakes only)                                                     |
| Three layers by folder; an agent's own memory never granted to another                          | Search by words with no key (`tsvector` and GIN, FTS5 locally); by meaning with pgvector when an embedding model is set |
| Read and write granted separately in `agent.yaml`                                               | Cut at headings, addresses kept, 2 KB budget filled with whole passages, no repeats, nothing rather than weak           |
| Trust per field across runs; only trusted values name a subject                                 | Data class: set, source, document; stricter allowed, looser refused                                                     |
| Personal fields sealed before storage; one year after last write; `keepDays`                    | Everything untrusted, approved lessons included                                                                         |
| "Do not remember" marker; `subject:show` and `subject:erase`                                    | `knowledge:sync` with its report and a yes before money is spent; scheduled syncs                                       |
| `thread` subject and the `Conversation` memory; `.orContinue()`                                 | One embedding model pinned per set                                                                                      |
| Events without subject ids; the notebook on the view; fakes                                     | Events with passage ids only; the bookshelf; fakes                                                                      |
| Driver wire `memory: 1` and its conformance suite                                               | Driver wire `knowledge: 1` and its conformance suite                                                                    |

### 8.2 Where they are kept on AWS

- **Decision:** memory and knowledge stay in the **run database** (same Aurora cluster, same Baori schema). No second store.
- **pgvector:** Egret switches the `vector` extension on when it creates an environment's database (`attachEnvironment`). Without it, knowledge works by words (the conditional migration already handles that).
- **Never on the front desk** (Ruled M2, 15:41).
- **Why:** "all rules in the guard, the driver is simple storage" holds, erase stays in one place, and one store with personal data is easier to secure than two.
- **Today:** the store holds them on both backends. The Data API work of A1 covers them.

### 8.3 The memory key (Ruled M1, 15:41)

- **Decision:** on a cloud target the memory key is a **secret in the customer's secret store**, read by name with the 5-minute cache (B23).
- **Egret generates it inside the customer's account** when it attaches an environment (32 random bytes made by the access template, encrypted with the customer's key). **Egret never sees the value.** There is no downloadable copy.
- Every agent of one environment reads the same key.
- **Protected from deletion:** the longest recovery window the secret store offers; the gate refuses to remove the key while the environment's database exists; the environment screen shows one line: "This key unlocks personal details in memory. Deleting it makes them unreadable."
- Rotation is after launch (re-sealing every personal field is a planned job, like an embedding re-read).
- **Why:** losing the key loses every personal field. A downloadable copy is one more place a key can leak, and the secret store already has a recovery window.
- **Today:** `BAORI_MEMORY_KEY` from the guard's environment; a live guard on Postgres refuses to start without it. Keep that refusal; change only where the value comes from. Since 19 November 2026 (B23) it is read by name through the secrets reader, from the secrets folder or the environment, with the 5-minute cache; the refusal stays and names where it looked, and `BAORI_MEMORY_KEY_PREVIOUS` opens what the old key sealed.

### 8.4 Waking the database

- A run that recalls or searches needs the run database; every run writes to it anyway, so memory adds no new wake.
- On chat after a quiet night the first answer waits for Aurora (about 15 seconds; 30 or more after a day paused), handled by "callers who wait" (B25).
- **Proposed:** when an agent with memory or knowledge sits behind a chat entry, Egret's agent screen suggests the Advanced minimum "awake in business hours", with its estimated cost. Nothing is switched on by itself.
- **Today (change 01MB37BD0HW1KNX762YG2NNEKX, 31 December 2026):** a caller waits for the database while it wakes, and by 25 seconds reads a named answer that says nothing was started (`test/sleeping-database-go-proof.test.ts`). A location gate sets whether the database pauses or stays awake and wakes it within 5 seconds (`TestAC94TwentyWakesAndOneMoreSendOneStatementAndEachIsAnsweredWithinFiveSeconds`). Limit: a guard that starts while the database is paused waits up to 60 seconds with no door open.

### 8.5 A sync is a run (Ruled M4, 15:41)

- **Decision:** a knowledge sync is a run: recorded, budgeted with its own budget line, drawn on the living view, able to fail visibly.
- Scheduled syncs fire from the wake scheduler (B9a), from `entry.schedule(Policies)…` as today.
- Reading a source is page by page with a bookmark (B11). Each document is its own item, so a sync is a **"for each" loop** (B13): Egret's slice policy may run it in lanes and in slices with checkpoints; on one server it is one process.
- Embeddings are made per document inside the loop against the budget; when the budget ends, documents stay searchable by words and wait (built behaviour).
- The yes before money is spent stays (given once in config for schedules).
- **Folder sources live in the image.** A deploy with changed files triggers one sync after release. **Proposed.**
- **Why:** a sync costs money and can fail, so it must be visible like everything else, and a big Drive folder must survive the 15-minute ceiling.
- **Today:** built on 19 November 2026 (change 01M7SDBKYCKCMDCRE2N459BAF0): every applied sync, by `knowledge:sync` or a schedule, is a recorded run of agent `knowledge:<set>` (D-01M7SR5BPAJEWBCRMT6H0F1TZP) whose built-in plan is one for each step, `documents`, kept with the run so the living view draws it; the step keeps the counts and cost, and a sync that fails ends its run failed with the sentence. Each source is read page by page from a bookmark, a connection source through the shared `connector/pages` reader and a folder 100 files a page, and each document is one item of the for each loop, run through the loop driver in one lane on one server; its checkpoints are written in batches of up to 500 items to the loop checkpoint book (schema 12), never per document. A sync run found running when the guard starts again is handed by the engine to the sync service, which goes on from its bookmark; a document written after the last checkpoint is found unchanged, so none is written twice (acceptance 20, AC-6). A resumed sync embeds nothing, its documents searchable by words and waiting for the next sync (D-01M7STS3DD0085B90XF8PP9GNR). A scheduled sync's embeddings count on its own `knowledge:<set>` line of the month spend table (D-01M7SR5CX7QJESS871QPBGTTCT), under the payer's month budget; a document the budget cannot hold stays searchable by words and waits, and the yes before money is spent stays. A second start of a running sync is refused with a sentence naming the running run, and `knowledge:sync` prints the run id beside its report. Slices that hand a sync over to the next invocation wait for the Lambda driver.

### 8.6 Sources that need a sign-in

- Drive, Notion and SharePoint are connections, set in Egret, kept in the customer's cloud, signed in through the customer-owned OAuth app (pull request 41). Egret shows only that a set has a source of that kind and whether its sign-in is valid. Never a folder name or document title.

### 8.7 Embedding models

- At launch: OpenAI, any OpenAI-format service (Mistral), local. Words work with nothing.
- **Amazon Bedrock embeddings: after launch** (Ruled M3, 15:41).

### 8.8 Close the open knowledge items

**Today (30 November 2026, change 01M8PZ3BGC43F2XEMK2R9G2X7E):** built. The console action of the last row came with change 01MB37BD0HW1KNX762YG2NNEKX. The embedding-model check refuses at build; check 15 with shaping on is proven; the correct command ships (see 8.9).

| Item                          | Decision                                                                                                                     |
| ----------------------------- | ---------------------------------------------------------------------------------------------------------------------------- |
| TD-01M7AQ8TP1SJ5C8BKCFR88X0NY | A changed embedding model becomes a **planned re-read** with its cost shown; never a silent switch                           |
| TD-01M78JRK7D7DTW6N4B8BVQ41AN | Prove guard check 15 (model shaping switched on): fits the budget, marked shaped, lists sources, originals in the run record |
| Open TD                       | A set pinned to an embedding model is refused at build when no driver declares search by meaning                             |
| Rule 15, missing              | **Correcting a record:** a command and a console action, recorded as written by that person                                  |

### 8.9 The "personal data" permission (Ruled M5, 15:41)

- **Decision:** a new permission, "personal data", for show, erase and correct. It is checked by the runtime and offered in Egret's permission catalogue.
- **Why:** it keeps erasure away from people who only deploy.
- **Today (30 November 2026, change 01M8PZ3BGC43F2XEMK2R9G2X7E):** built. `personal-data` is a `keys.json` permission checked by the runtime for show, erase and correct; operator does not imply it; the dev key holds it on fakes only. `baori subject:correct` ships. The console action is built too (change 01MB37BD0HW1KNX762YG2NNEKX): a signed-in person needs `personalData: true` in `approvers.json` and a fresh step-up. Egret's permission catalogue entry is a follow-up.

### 8.10 What Egret may see (Ruled 12 Nov, unchanged)

- **May show:** names of memories and knowledge sets, subject kinds, source kinds, data classes, retention, counts, the last sync's counts and cost, the pinned embedding model's name. Read live through the console, not stored.
- **Never:** content, a subject's id, a question, a document title. The boundary canary suite (R76) covers all four.

---

## 9. Phase E: Baori shipping and the drivers

These are what Egret is blocked on. The public npm release pipeline stays last (Ruled 11 Nov: "Pipeline at the end"); Egret only needs a runtime image built from the repository, which E1 gives.

### E1. The runtime image

- **Decision:** a container image holding the guard and the worker, built from the repository, usable in Egret's compose file (Egret 3.2) and as a Lambda image (A2 decides the bootstrap).
- **Why:** Egret cannot run one agent until this exists.
- **Today:** built. Phase A's Lambda image grew in place into one runtime image (`docker/runtime/`) holding the guard and the worker. One entry, the bootstrap, runs it two ways: under the Lambda Runtime Interface Emulator (the default `CMD`, unchanged) and as a long-running server when the entrypoint is overridden to the bootstrap with `AWS_LAMBDA_RUNTIME_API` unset, how Egret's compose file runs it. The server mode is non-root, read-only root with a tmpfs scratch, one published port. Two Docker proofs behind the `dockerproofs` tag: the existing RIE test still answers a run against the renamed image, and `runtime_server_test.go` boots the image as a server and confirms the guard serves the API with the worker co-started. Finishing a real agent's run in the container needs the full TypeScript agent worker wired into the image (the Phase A follow-up); it is an open item below.

### B26. `baori build` builds the image

- Builds a signed, small container image: not root, read-only, one port.
- **Refuses** an image that bundles model weights or a model server (B30: models are always reached as connections).
- **Warns** when the image is larger than a set size (config).
- **Today:** built. `baori build --image` builds the small hardened agent image on top of the runtime image: the generated Dockerfile is `FROM` the runtime image, copies the compiled plans, entries and tools, sets a non-root user and one exposed port, and adds no build-time network step. It refuses, before any docker build, an image whose context bundles a model weight file or a model-server dependency, naming each find (B30), and warns, never fails, when the built image is over the ceiling (default 500 MB, overridable by `--max-image-mb` and `baori.config` `build.maxImageMb`). The default `baori build` (no `--image`) stays plans-and-config only and needs no Docker, so the hermetic default run is unchanged. Section 11.4 acceptance test 12 passes.

### E2. Signing

- Images are signed with the **customer's key**. The gate runs only images signed with that key.
- **Builder choice:** the signing tool. Record why.
- **Today:** built. Images are signed with the customer's key through **cosign** (Sigstore), chosen on maintenance and security (see the decisions log). `baori build --image --sign-key <key>` signs the image's cosign simple-signing payload, the same document `baori ship` signs and `imagesig` checks (D-01M8057RKY0KHRJZGKV8RNV1J4); verification passes only for that key and refuses a wrong key or a tampered image. Proven locally behind the `dockerproofs` tag: a test key signs, verification passes, and a wrong key and a tampered digest are both refused. Built on 22 November 2026: an image pushed to a local registry:2 is signed and verified by digest with a key made in the test, and imagesig refuses an unsigned image, a tampered digest, a tag-only reference and a wrong key (`TestAPushedImageIsSignedAndVerifiedInTheRegistry`, `TestRegistryRefusesUnsignedTamperedTagOnlyAndWrongKey`, under `npm run test:dockerproofs`). No key path or key body reaches a log or an error.
- **Today (change 01MB37BD0HW1KNX762YG2NNEKX, 31 December 2026):** a location gate checks each image with `BAORI_IMAGE_KEY`, the key a server uses. Without it a deploy at the gate is refused before anything changes, and stop and wake still work (`TestAC50TheImageKeyRefusalsHaveTheirOwnCodesAndRollNothingBack`).

### B27. `baori ship` and `baori deploy`

- `baori ship` builds, signs and hands over to Egret when Egret is used.
- `baori deploy --target <driver>` deploys a signed image with the customer's own credentials, without Egret (Ruled 14:42). This is the exit path.
- **Today:** built (change 01M7YRSJ3006C4YRC6KKZX16VW, 21 November 2026). `baori ship` builds the plans and the image, signs the image's cosign simple-signing payload with the customer's key through the build/image signing seam, keeps the payload and bundle in `.baori/ship`, and hands the release to Egret with a scoped key sent only as a header and an idempotency key per environment and digest; `--dry-run` prints every field that would be sent and sends nothing. `baori deploy --target server` checks the image with cosign, then runs `runtime/cmd/deploy`, which checks it again with `imagesig` and refuses an unset key, a tag-only, unsigned or wrong-key image before any change, with a named code (D-01M7Z6MAQVNAKG64MA8VJ9Q344). There is no default key in any environment. Every failure names its step and how to recover, a rerun is safe, and no secret reaches the output, an error or Egret.

### B28. The driver contract and all drivers are open (Ruled 14:45)

| Method                             | What it does                                                                                                                           |
| ---------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| `verifyAccess`                     | Proves the credentials work and have exactly the rights needed                                                                         |
| `createLocation`                   | Creates shared resources for one account and region                                                                                    |
| `attachEnvironment`                | Creates an environment's run database (with `vector`), object store, front desk, front door, secrets path (with the memory key), roles |
| `deploy`                           | Deploys a signed image; keeps older versions while runs are pinned                                                                     |
| `applyScaling`                     | Lanes, reserved capacity, memory, sleep settings                                                                                       |
| `wake` / `sleep`                   | Wakes or lets sleep the agent and its run database                                                                                     |
| `schedule` / `unschedule`          | The wake scheduler of B9a                                                                                                              |
| `pause` / `stop` / `emergencyStop` | The B7 table                                                                                                                           |
| `health` / `metrics`               | Reads health and numbers without waking anything                                                                                       |
| `estimateCost`                     | Always labelled as an estimate                                                                                                         |
| `inventory`                        | Everything this driver created, by tags                                                                                                |
| `remove`                           | Removes running things; **never deletes data**                                                                                         |

Every driver answers the capability questions in its own documentation before it is built: database reach without standing network cost; database pause and wake time; front desk store; invocation ceiling and streaming; WebSockets; one-time and repeating wakes; queue; secret store; object store lifecycle; account concurrency limits and reserved capacity.

**Build the AWS driver so nothing in Baori's core assumes AWS.** Cloud words stay inside the driver.

- **Today:** built (change 01M7YRSJ3006C4YRC6KKZX16VW, 21 November 2026). `docs/drivers/server.md` answers the capability questions before the driver. `runtime/internal/drivers/drivertest` is the suite every driver runs (remove never deletes data, deploy keeps pinned versions and rolls back, estimates are labelled, inventory by tags, unsigned or wrong-key images refused, no secret in outputs). `runtime/internal/drivers/server` is the first driver: in-process timers through `wakes.Inside`, pause, stop and emergency stop through the controls package, containers through `egret.ContainerEngine`, additive migrations before the new release takes traffic, older releases kept while runs pin them, and remove keeps the run database and volumes.
- **Today (change 01MB37BD0HW1KNX762YG2NNEKX, 31 December 2026):** an environment carries the owner that attached it, and a deploy to one of another owner is refused before any write; the shared suite checks it for every driver (`TestTwoOwnersNeverShareATag`). On AWS each run records the release and function version it started on, a waiting run goes on with that version, and at most 5 older releases may have waiting runs (`TestAC105AnAnsweredRunGoesOnceToTheVersionItStartedOnAndFinishesThere`, `TestAC103TheGateRefusesADeployOverTheLimitWithItsCountsAndPutsNothingBack`). On a server, Azure, Google Cloud and DigitalOcean only the plan is pinned (TD-01MB44YXXMM8VF2ZCYKCYAFQ3Y). `remove` is refused while a run waits, lists what stays and deletes no data. Baori deletes no image: `baori deploy --target aws --images` only reports (`TestAC109TheImageReportWritesNothingAndNeverReachesTheRegistry`).

### B29. The clouds

- **AWS (now):** Lambda container images outside any VPC; Aurora Serverless v2 via the Data API (NAT only if A1 fails); DynamoDB front desk; S3 with lifecycle rules; API Gateway HTTP front door and WebSocket API; Lambda function addresses with response streaming; SQS with dead-letter queues; EventBridge Scheduler; Secrets Manager or Parameter Store (EO4); CloudWatch. 15-minute ceiling.
- **Azure, Google Cloud, DigitalOcean (later):** each answers the capability questions first. None pauses its database by itself; decide per cloud.
- **No Kubernetes** (Ruled 14:34).
- **Today (change 01M8HT3D7RWRDKE506V8H6E9JV, 28 November 2026):** Azure (Container Apps on the Consumption plan, Azure Database for PostgreSQL Flexible Server, ACR Basic), Google Cloud (Cloud Run services, Cloud SQL, Artifact Registry) and DigitalOcean (App Platform, managed Postgres, DOCR Basic) are built in `runtime/internal/drivers/azure`, `gcp` and `digitalocean` on one shared `drivers/rest` client and `drivers/jobrun` types, with no cloud SDK. Each passes the shared driver suite on fakes of the documented shapes; none has run against a real subscription, project or account, so the live numbers are open items in `docs/drivers/azure.md`, `gcp.md` and `digitalocean.md` and in tech debt. The run database is the smallest Postgres on each cloud, the front desk is a Postgres table, held wakes live in the run database and are fired by one repeating job (DigitalOcean from its always-on loop), credentials are secret-based and keyless federation is debt, and Sleep and Wake are built on Azure and Cloud SQL, never automatic, and unsupported on DigitalOcean. The standing monthly estimates are dated tables: about 23.98 USD on Azure and 25.15 USD on DigitalOcean. `baori deploy --target` registers all three with the registry push held in memory and images pinned by digest. On AWS, a parallel group sends its branches to their own Lambda invocations and `baori deploy --rollback` redeploys a kept release without a rebuild.
- **Today:** the AWS driver is built in `runtime/internal/drivers/aws` (change 01M7YRSJ3006C4YRC6KKZX16VW, 21 November 2026). Every client signs through `runtime/internal/sigv4` and the `baori.drivers.aws.endpoint` seam, with no AWS SDK and no emulator-only path, and a test run refuses any endpoint that is not local (`TestEndpointMustBeLocalInTests`). It covers Lambda container images outside any VPC with a response-streaming function address, Aurora Serverless v2 through `store/dataapi` unchanged, a DynamoDB front desk that passes the front desk conformance suite unchanged (`TestDynamoFrontDeskConformance`), S3 with lifecycle rules, an API Gateway HTTP front door and WebSocket API, EventBridge Scheduler wakes and Secrets Manager holding the memory key. It passes the shared driver suite on a fake and on the Floci emulator (`TestAwsDriverPassesDrivertest`). Section 11.4 acceptance test 13 passes on Floci (`TestDeployTargetAwsAcceptance13`): a signed image deployed with the customer's own credentials answers through the front door, and an unsigned one is refused. Every real-AWS number is an open item with its `awssandbox` test in `docs/drivers/aws.md`. Azure, Google Cloud and DigitalOcean are not built.

### E3. The server driver and the connector

- The server path stays ("Use my own server", one line on screen). The server driver keeps today's in-process timers and the outbound-only connector of brief v2.1. Egret's steps 3.2 to 3.5 and 5.2 are this path.
- **Today:** the outbound-only connector is built as the standard-library-only package `runtime/internal/egret`, with a `runtime/cmd/connector` command, separate from the vendor connector package (change 01M7WBCS2F0P6WVEA6X6MBMHMP, Egret build-brief section 36, frees Egret steps 3.2, 3.4 and 5.2). Enrolment makes the key pair on the server, sends the public key, and shows the two fingerprints (the server key and Egret's pinned document key) a person confirms before any document applies. Every outbound request is signed with the server's key as a detached signature over method, path, body hash, time and a one-time number; every desired-state document and permission snapshot is signed with Egret's document key, checked against the pinned public keys and reusing `runtime/internal/signing` (`SignJWT` / `VerifyJWT`, ES256 JWS), with `keys.Hash` for the stored material. Each document carries a sequence number from its issue time, and the connector refuses anything not newer, for the desired state and the permission snapshot independently. The connector's actions are a closed list, an unknown action refused and reported, an unsigned or wrongly signed image refused. Every sync reports the sequence numbers and hashes of the last applied documents, and a restored Egret reporting a document the connector has no record of issuing opens a reconcile case: removals re-apply by themselves, additions and widenings wait for an owner, and nothing wider is applied while a case is open. Observed state is codes, numbers, identifiers and times in schemas that allow no extra fields, with health and last seen. The runtime image runs the connector beside it through the `connector` profile in `docker/compose.yaml` and `docker/runtime/connector.Dockerfile`. Ten High Table rulings hardened the connector and are recorded in `docs/decisions-during-build.md`: out-of-band confirmation of both fingerprints, the never-older gate over rotations too, fully coded observed state, an idempotency key stable across retries, reconcile carried in the sync reply, the run-id end-to-end proof, its own control-plane module, the container Runner seam, durable per-environment state and secret-store delivery of the enrolment code and document key. The package is built against acceptance criteria AC-1 to AC-29, stays at 95.7 percent coverage, with every failure case of Egret section 36 proven at Layer 1 and one `dockerproofs` compose test that boots the image, enrols, syncs and drives a run through `POST /api/runs` from outside the container. This frees Egret steps 3.2, 3.4 and 5.2.
- **Today (change 01M8C40D2S6ANM5SDXQ5VNPSYS, 26 November 2026):** the Docker proofs are `TestComposeLaptopRoadWithNoEgret` (the laptop sends source and desired state on the runtime road, no Egret) and `TestComposeProductionGoLive` (Go live to production). They replace `TestComposeConnectorEnrolsSyncsAndDrivesARun` and the egret chain release compose test described below.
- **Earlier (change 01M7YRSJ3006C4YRC6KKZX16VW, 21 November 2026):** the connector is proven end to end in Docker. The old `TestComposeConnectorEnrolsSyncsAndDrivesARun` brings up the compose `connector` profile (runtime, connector and stand-in Egret images, healthchecks, `depends_on` `service_healthy`), enrols with a single-use code, confirms both fingerprints, applies a cosign-verified signed desired state through the apply pipeline and drives a run through `POST /api/runs` from outside the containers; `TestComposeRefusesWrongSignature`, `TestComposeRefusesOlderDocument`, `TestComposeRefusesActionOffList` and `TestComposeReplayChangesNothing` prove each refusal is counted in observed state and changes nothing. The run is proven by its count in observed state, not its id (D-01M7YWZ6P3YCND15ZXBMMAXCRR). The sync reply also carries the signed calls list for E5 (D-01M7Z0326703SRQY3RH9CPHGEE).
- **Today (change 01MB37BD0HW1KNX762YG2NNEKX, 31 December 2026):** a location gate takes one signed operation at one route, from a person or from Egret with a gate key the customer pins (`TestAC77TheGateKeyOpensNoOtherRouteOfTheGate`). An upload is signed for one location and refused at any other (`TestAC72AnUploadGoesLiveOnlyAtTheLocationItWasSignedFor`). Egret's own sender is not built here.

### E4. Sign-in from Egret to the runtime console

- The console in the customer's cloud accepts Egret's sign-in (Egret holds identity), with step-up as ruled: passkey first; window 60 minutes idle, 8 hours at most; always asked again for secrets, production changes, deletes, approver changes, cloud account links, and **show, erase or correct a person's data**.
- **Today:** the owner's sign-in commands exist in the guard, and the relying-party side is built: the console keeps durable DB-backed sessions that survive a guard restart, session bounds come from config (60 minutes idle, 8 hours at most), a framed pane route lets only Egret's product origin frame it while full pages stay frame-ancestors 'none' and X-Frame-Options DENY, a typed shell-to-pane postMessage channel carries no credential and no business content with a 5-second unreachable fallback, a per-request live permission re-check fails closed, and the audience is one environment and one company with ID-token nonce first-use and replay refusal. ES256 is kept; EdDSA was not added.
- **Today (change 01M7YRSJ3006C4YRC6KKZX16VW, 21 November 2026):** Egret signs people in to the runtime console as a named issuer: the runtime exchanges the code with Egret itself and checks the identity statement for its environment, company and permission snapshot. Every guarded action asks for a fresh confirmation bound to that one action, a high-risk answer included (D-01M7Z6M9YQS5WZ866XMVRAEBCN); the console opens the prompt and resumes the action, challenges live in the run database so any replica redeems them once, operator keys are audited by key name (D-01M7YXBQK4QNGF8M8VCRBFJ899), and it works in iPhone Safari and mail apps or falls back to the full page. Email approvals open a server-rendered confirm page (`runtime/internal/mailconfirm`): a sealed, single-use, expiring link; GET only shows; one POST answers; a high-risk answer goes to the full page and its step-up confirmation. Emails carry no business details by default.

### B24. The event stream and broadcast drivers

- The AG-UI stream with `seq` stays. Drivers: the built-in stream (server-sent events, exists), the Pusher-protocol driver (Reverb, Pusher, Soketi), and an **API Gateway WebSocket driver** in the client SDK.
- Rules: reconnect and resume from the last `seq`; a heartbeat under 10 minutes; model text in batches of about 100 to 200 ms; **references, never content, for anything large**.
- **Today (change 01M7YRSJ3006C4YRC6KKZX16VW, 21 November 2026):** live updates run behind one broadcaster over the built-in SSE, the Pusher protocol (Reverb, Pusher, Soketi; proven against Soketi in `docker/compose.streams.yaml`) and API Gateway WebSocket. All three pass one conformance kit: resume from the last `seq` in pages of 500, heartbeats below each driver's idle limit (5 minutes for SSE and WebSocket, the activity timeout on Pusher), model text forwarded in whole 100 to 200 ms batches, references for any body over 8192 bytes served at `/api/runs/{runId}/refs/{sha256}`, and private channel auth and WebSocket tickets checked per run. `@baori/stream-client` follows a run over any of the three.

### B25. Callers who wait (Ruled 14:42, 15:05)

1. Finishes within about **25 seconds**: the answer in the same call.
2. Chat and API callers wanting one long answer: a **streaming address** (up to the ceiling).
3. MCP callers: **MCP Tasks**, reading the status card from the front desk.
4. Everyone else: "accepted", the run id, and a way to follow (WebSocket or status address).

No caller ever times out silently.

- **Today (change 01M7YRSJ3006C4YRC6KKZX16VW, 21 November 2026):** a waiting caller is held at most 25 s (D-01M7Z6M95QY8N53KWF3T2KK9X1; the ceiling stays 60 s for server targets). Every 202 carries the run id and follow links to the status address and the event stream. One long answer is followed on the event stream with heartbeats. MCP clients on 2025-11-25 call slow tools as Tasks that read the status card from the front desk; clients on 2025-06-18 get follow links. `TestNoCallerTimesOutSilently` runs one slow run through all four modes. Fifty parallel entry calls with one Idempotency-Key start exactly one run on the runtime image, and a retry returns the first run (`TestLaunchGateRepeatedEntryCallStartsNoSecondRun`).

### E5. Calls between agents

- Runtime to runtime over HTTPS, signed both ways, checked against a signed who-may-call-whom list. Works with Egret down. Lands on the callee's front door.
- **Today:** built (change 01M7YRSJ3006C4YRC6KKZX16VW, 21 November 2026). An agent calls an agent in another runtime through a connection with the driver `agent` in `config/connections.ts` (`url`, `environment`, `entries`), whose entries compile to write tools a plan calls as tool steps (D-01M7Z87XP5ZHAN9FA345K05CBF). The caller's guard, never the worker, checks the who-may-call-whom list Egret signs with its document key (D-01M7YSNFC66PM3PZHQV5JNNWK8), signs the call with its runtime's key and sends it over HTTPS with the step's operation id as the idempotency key; the callee checks the signature, nonce and list before its front door and lands the call there as caller kind agent; the caller verifies the callee's signed reply. The list is verified once per version, never older and kept on disk, a runtime with no verified list refuses every call, and calls follow the 25 s answer-or-202 rule. `TestComposeCallsBetweenAgentsWithEgretStopped` proves it in two containers with Egret stopped and its key pinned: shop's guard makes the listed call to desk's HTTPS front door and the run completes with desk's run id, an entry the list does not give shop is refused by shop's guard before it is sent, and the listed call lands again after desk restarts.

---

## 10. Phase H: Momo and the Business Brain picture

**Ruled (17 Nov, 15:41):** Momo and the Business Brain picture are built **before launch, at the end**, so the website can go live while they are built behind the scenes.

**Before this phase starts, Haider must rule the open decisions in 12.2 and 12.3.** The designs are agreed in shape; several parts are still proposals.

### H1. What the learning hooks need (free, in Baori)

The memory wire schema reserves them; the guard does not act on them yet.

- **Decision (rule 16 and learning loop section 15):**
  1. **An entry can be learned:** it records where it came from (written by a run, brought in by a person, or learned) with the lesson's evidence and who approved it.
  2. **An entry can be waiting:** it exists, but no agent can read it until a person approves.
  3. **Entries have versions,** with one-step undo.
  4. **A knowledge set has a home:** the run database by default, any connection the business picks (needs the "usage families" item TD-01M70H53JG3PHFSRKF1N0XNM0T: memory and knowledge on a named connection).
  5. **A proposals inbox** that is the console's existing approval inbox.
- **Why:** "the hooks are free, the learner is paid" (Ruled 11 Nov, 22:56). Others can build on the same hooks.
- **Done when:** a waiting entry is unreadable by every agent until approved, a learned entry shows its evidence and approver, and undo restores the previous version, on both stores.

- **Today (change 01M804BX743JSRJZK9P7MTRT0E):** built on 22 November 2026 on the embedded file, on Postgres and on the Data API store, in schema version 14 (see the store instructions, section Schema version 14). One layer in `runtime/internal/hooks` wraps the memory and knowledge drivers. An entry records its origin (a run, a person or learned) with the lesson, the evidence and the approver (`TestEveryWriteCarriesItsOrigin`). A waiting entry is unreadable on every read path (`TestAWaitingEntryIsUnreadableOnEveryReadPath`, `TestOnePredicateDecidesReadability`) and readable once approved (`TestApproveMakesAWaitingEntryReadable`). The last 10 versions of an entry are kept (`TestTheLastTenVersionsAreKept`) and undo restores the previous version as a new one (`TestUndoRestoresThePreviousVersionAsANewVersion`). A knowledge set's home is the run database unless `config/knowledge.ts` names a connection whose connector declares `documentHome` (store, list, update a document); `baori build` refuses a name `config/connections.ts` does not hold (`usage-unknown-connection`), a connection with no `documentHome` (`usage-no-document-home`) and any home for memory but the run database (`usage-memory-home`). The guard writes each learned entry as one document in the set's folder only, carrying its reason, data and approver; an update checks the version it read (S3 ETag, Drive file version) and a changed document is a named conflict, never a retry loop (`TestAHomeWritesOneDocumentAndRefusesAStaleUpdate`). A search of a home that cannot be reached fails with a named error and answers nothing, and a waiting entry is never in an answer (`TestAnUnreachableHomeFailsSearchWithANamedError`, `TestWaitingEntriesStayHiddenOnAConnectionHome`). The proposals inbox is the console's approval inbox: a proposal is an approval with a proposal card (`TestAProposalIsAnApprovalWithAProposalCard`, `TestAProposalIsReachableInTheOneInbox`), only a verified person who holds `approve-lessons` may answer (`TestOnlyLessonApproversMayAnswer`, D-01M80B197MF8PA2YEX9GWREBN3), and an undo asks for step-up (`TestUndoWithoutStepUpIsRefused`). TD-01M70H53JG3PHFSRKF1N0XNM0T is closed; the cache family is TD-01M80CEWXFV5D3FV9RJSGKD7N2.

### H2. Momo, the learner (paid)

**Its rules (all Ruled 11 and 12 Nov):**

1. A lesson never comes without its evidence: reason, rationale, the data behind it.
2. A person always approves. Nothing applies itself. One proposal at a time, per agent (8 of 10 may be approved).
3. One business. Never across companies. On the business's own side.
4. The loop must end in a better agent, deployed.
5. Consolidation reviews the whole fleet and may propose to improve, create or remove.
6. Developers build agent changes: an approved proposal becomes a brief, sent as a ticket to the business's connected system (Jira first), or to Claude Code; the team's normal process follows. The loop never builds or deploys by itself.
7. Two paths: a lesson that changes what an agent knows (knowledge or memory) takes effect at approval; a lesson that changes the agent becomes a ticket.
8. Approve first, then write: after approval, AI (possibly Momo) writes all approved lessons in together and decides where each goes; **the result goes live at once when the checks pass**, with no second confirmation.
9. "Better" always starts from the agent's own measures (its three numbers: does it work, what does it cost, is it safe; plus its success criteria). Outcomes from a connected business system are an optional extra.
10. Never a name: a lesson never names, counts or ranks a person; evidence shows the role and how many different people.
11. One signature is enough: approving is a permission.
12. Setup takes five minutes at most: switch on, confirm what it found, done.
13. Consent is the customer's.
14. Sold as our own agent, built the same way as any Baori agent; included in higher plans, a paid extra on lower ones; the customer's own model keys pay its tokens.

**How it runs (the ladder, Ruled):** 0 approved knowledge and memory; 1 every run recorded; 2 each agent's lessons from its own data; 3 learning across the agents of one business; 4 consolidation with data and memory; 5 a proposal to a person; 6 approved, it becomes knowledge, memory or a ticket. Level 6 feeds level 0.

**What it takes from the market (Ruled 11 Nov, 23:18, "add all"):** proof travels with the proposal (replay on the exposing case and a kept set of good cases); rules before it starts (the manifest's `never` list first); more signals grouped into named issues; "this AI step can become a rule" as a kind of lesson; the human's answer as first draft; contradictions and duplicates as kinds of proposal; a teach action on one run; a success verdict per run and a confidence per lesson; a weekly health report; versions, a tested copy and undo; asking your runs a question (later).

**Guards on the rewrite (Proposed, to confirm in 14.4):** only learned knowledge is rewritten, never a connected document; code checks every approved lesson is findable, nothing disappears unless a lesson said so, no refused lesson appears; the proof runs again; on failure the lessons are added as plain entries and the failed rewrite is reported; every write is a version with undo; the approver gets a summary of where each lesson went.

**Never:** a lesson that widens permissions or budgets or lowers a threshold.

**What Egret shows:** counts and status only; content is drawn by the console. Egret adds the module to the plans and checks the licence (decision 21 reserved a licence check).

**Momo's name:** a trademark check is still to do before public use.

- **Today (change 01M804BX743JSRJZK9P7MTRT0E):** built on 22 November 2026 as `packages/momo` (a Baori agent, built the way any agent is: the test 'AC: Momo compiles as a Baori agent') and the Go packages under `runtime/internal/learning`. Signals: every surprise becomes a signal, twice the median is the boundary, and the scan covers 50 agents of 10,000 runs a week (`TestEverySurpriseBecomesASignal`, `TestTwiceTheMedianIsTheBoundary`, `TestMomoCoversFiftyAgentsOfTenThousandRuns`); the budget share is a hard stop (`TestTheBudgetShareIsAHardStop`); only runs that ended well are kept as good cases (`TestOnlyRunsThatEndedWellAreKept`). Lessons: never a name, never a widening (`TestNeverANameNeverWiden`), a refused lesson is not proposed again, and an open lesson never gets a second proposal (`TestARefusedLessonIsNotProposedAgain`, `TestNoSecondProposalForAnOpenLesson`); consolidation and matching are code, and the fleet review gives the top five (`TestConsolidationAndMatchingAreCode`, `TestTheFleetReviewGivesTheTopFive`). Two paths: eight of ten approved lessons go live after the checks and a failed write leaves the entry waiting (`TestEightOfTenApprovedGoLiveAfterTheChecks`, `TestAFailedWriteLeavesTheEntryWaiting`); every rewrite guard fails closed, only learned knowledge is rewritten and the approver is told where each lesson went (`TestEveryRewriteGuardFailsClosed`, `TestOnlyLearnedKnowledgeIsRewritten`, `TestTheApproverGetsWhereEachLessonWent`); the proof replays recorded answers only (`TestReplayUsesRecordedAnswersOnly`); an agent change leaves only as a ticket, and one that widens a limit is refused at apply (`TestAgentChangesLeaveOnlyAsTickets`, D-01M80AAEGZMVCFMMR6606R9B4R). Tickets: one brief renders for both readers, one ticket per lesson, the console is the fallback, and shipped is marked once (`TestOneBriefRendersBothReaders`, `TestOneTicketPerLesson`, `TestNoTicketSystemFallsBackToTheConsole`, `TestShippedIsMarkedOnce`). The weekly health report names no person (`TestTheWeeklyHealthReport`, `TestTheReportNamesNoPerson`) and is kept in `learning_cursors` as `report:<week>` (D-01M80ARNB8C2E9JP3SE4DEVWHX); an expired proposal closes as not answered (`TestAnExpiredProposalClosesAsNotAnswered`). The licence check fails closed, with no grant the switch shows disabled and spends nothing, and setup is switch, confirm, done (`TestAc72ABadLicenceFailsClosedWithANextStep`, `TestNoGrantDisablesTheSwitchAndSpendsNothing`, `TestSetupIsSwitchConfirmDone`). Only Momo is offered the `baori` tools (`TestBaoriToolsAreMomosOnly`). Wired in the live guard, Momo's signals work end to end (`TestMomoSignalsOnceWired`). Price and plans (M-8) are deferred.

### H3. The Business Brain picture

**Ruled:** the Brain is the guard of the business; nothing sits above it; every floor and agent is optional, the Brain is not; agents are very small; everything becomes an agent people can hire; Baori and Egret are the first business it runs; the Brain is the whole business, the lead is one part; our own case has no leads (sign up, pay).

**The picture (Proposed, design v1 section 4.3):** eight kinds of thing (market, offer, customers, work, money, people, numbers, rules), each with one small record:

| Field       | Meaning                                                                |
| ----------- | ---------------------------------------------------------------------- |
| `id`        | The Brain's stable id                                                  |
| `kind`      | What it is (`article`, `signup`, `invoice`, `page`, `person`)          |
| `keys`      | Its ids in each connected tool; how one thing in two tools becomes one |
| `state`     | From a fixed list per kind                                             |
| `holder`    | Who has it now: a small agent, a person, or nobody                     |
| `since`     | When the holder got it                                                 |
| `next`      | What should happen next, if known                                      |
| `floor`     | The floor it belongs to                                                |
| `dataClass` | public, internal, personal, secret                                     |
| `links`     | Other things it belongs to                                             |

Beside the things, **a log of every happening**: when, from which tool, agent or person, what kind, which things it touched.

**Two rules:** a thing with a holder and an old `since` is **stuck** and flagged; a happening with no agent to handle it is **counted** (that count tells Momo which agent is missing).

**Where it lives:** the environment's run database (Builder choice, Proposed), using Baori's store, memory and knowledge. It obeys the data boundary: Egret sees only codes, numbers, identifiers and timestamps.

**What fills it:** `intake`, the Brain's first agent, files every happening from connected tools in batches (each happening would otherwise be its own Lambda invocation).

**Scope question for Haider (12.2, H-1):** "the picture" alone stores data but shows nothing. The design's piece 1 ("See": the picture, inputs, measures, problems, a first board, the weekly brief) is the smallest useful slice and the pilot's first step. Recommendation: build piece 1 with the picture.

- **Today (change 01M804BX743JSRJZK9P7MTRT0E):** built on 22 November 2026 in `runtime/internal/brain` (picture, rules, inputs, tools, board) and `packages/brain`, in the tables of schema version 14. The picture holds the eight kinds in `group`, with `kind` as the specific type (D-01M8060G649MCC6D3P4213JQZP). Personal keys are keyed digests, derived per tenant from the memory key (`TestPersonalKeysAreKeyedDigests`, D-01M80AMRHGPME1JMK2B19YFMCF). Two things found to be the same are linked and flagged for a person, never joined (`TestTwoMatchingThingsAreLinkedAndFlaggedNeverJoined`, D-01M805F60STA7HWKZMXGQ1PSDP). A thing with a holder and an old `since` is flagged stuck once (`TestStuckBoundaryAndFlagOnce`; the stuck age is set per kind and is 7 days by default, D-01M8060G649MCC6D3P4213JQZP), and a happening with no agent is counted once (`TestAHappeningWithNoAgentIsCountedOnce`). Happenings follow the run record retention sweep and each entry keeps its last 10 versions (`TestHappeningsFollowTheRunRetention`, D-01M805G9W4HNPPPQZS0BA54WVN). Intake takes up to 5,000 happenings a tick in pages of 500 and skips when nothing is queued (`TestIntakeTakesFiveThousandInPagesOfFiveHundred`, `TestAnEmptyTickSkips`, D-01M805H41VY0A4A09QAA46M5G1). The See board counts by group, kind and state and lists the stuck and the unhandled (`TestTheBoardCountsByGroupKindAndState`, `TestTheBoardListsStuckThingsWithAgeAndUnhandledHappenings`), and what crosses to Egret carries no business content (`TestNothingCrossingToEgretCarriesBusinessContent`, `TestStatusCarriesNoBusinessContent`). In the live guard the picture tools answer on the `baori` connection (`TestPictureToolsOnceWired`) and subject erasure reaches every version 14 table (`TestErasureCoversEveryVersion14Table`). The free and paid split (H-8) and the public page (H-9) are deferred.

### H4. Order inside Phase H

1. H1 the learning hooks (free).
2. H3 the picture and `intake` (and piece 1 "See" if ruled).
3. H2 Momo: signals and lessons per agent, then consolidation and the fleet review, then the inbox and the two paths, then the ticket brief, then the weekly health report.
4. The pilot on our own sites: `intake`, `watch`, `brief`, read only.

- **Today (change 01M804BX743JSRJZK9P7MTRT0E):** followed. H1, then H3 with piece 1 "See" (ruled in H-1), then H2 with signals first, the pilot last: `examples/pilot-brain` builds `intake`, `watch` and `brief`, and only `intake` writes (the test 'AC: the pilot builds read only').

---

## 11. Testing: three layers (Ruled 15:35)

### 11.1 Layer 1: no cloud (most tests, seconds)

- Fakes and the server driver run everything in Docker.
- **Fast time profile** (`baori.profile = test-fast`): ceiling 60 s, slices 45 s, checkpoint every 5 s, park threshold 2 s. The default slice policy and Egret's package both accept these values.
- **Fake clock:** every time rule reads time through one clock interface (the engine already has one, `engine.Clock`); deadlines, reminders, 7-day approvals, retention and cleanup are tested by moving the clock.
- The scale test runs here. Egret's screens, permissions, step-up, billing and outbox are tested here.

### 11.2 Layer 2: an AWS emulator in docker compose

- Every AWS client takes an endpoint setting (`baori.drivers.aws.endpoint`, empty in production). No emulator-only code paths.
- A free MIT-licensed emulator first (Floci or MiniStack, **VERIFY** coverage of Lambda images, SQS to Lambda, DynamoDB, S3, API Gateway HTTP and WebSocket, EventBridge Scheduler, Secrets Manager or Parameter Store, CloudFormation, the Data API over a real Postgres container). LocalStack's paid Base plan only if something is missing; its free plan is non-commercial since 23 March 2026.
- Egret deploys the access template into the emulator as a local cloud account and goes through the gate.
- **Today:** the layer is built and proven on Docker for what Phase A's local half needs (change 01M7TMSWRX4RQ608Q4CWD0DF6Q, 19 November 2026). Every AWS client takes the `baori.drivers.aws.endpoint` setting (empty in production), reusing the `BAORI_DRIVERS_AWS_ENDPOINT` key the eventbridge driver reads, with no emulator-only code paths. The Data API tests run against koxudaxi/local-data-api over a real pgvector container, after Floci was tried first (its Data API is MySQL/MariaDB-scoped). Each Docker test is gated and skips cleanly when Docker is absent, so the default `go test` stays hermetic. B29 adds `docker/compose.aws.yaml` (Floci and a local registry) for the AWS driver, and Floci covers the whole driver surface (D-01M7YV94VJ81BS0JTBNG7HCRGZ); the Data API stays on local-data-api (change 01M7YRSJ3006C4YRC6KKZX16VW, 21 November 2026).

### 11.3 Layer 3: a real AWS sandbox account

- Nightly and before every release. Real IAM, real Aurora pause and Data API resuming, cold starts against the spike marks, concurrency, WebSocket limits, lifecycle timing, real quick-create and update access.
- Kept cheap and safe: dedicated account, everything tagged, nightly teardown, a budget alarm, sleeping databases.

### 11.4 Acceptance tests

**Baori**

1. A run parks on a slow tool, the process exits, a ticket resumes it in a fresh process.
2. A ticket answer arriving twice is applied once; one arriving before parking completes is applied after.
3. A deadline passes on a lost webhook; the run retries, asks or fails as declared.
4. A "for each" loop over 10,000 test items with tiny pages runs in lanes and matches the in-order result.
5. A "go through, carrying" loop never runs in parallel.
6. A crash mid-batch in a loop that creates outside records creates none twice.
7. A two-day job on one server crashes and continues from the last checkpoint.
8. `INDEX.md` is regenerated at every checkpoint and matches the run database; big runs have per-step indexes.
9. Front desk: expired items ignored; on disagreement the run database wins.
10. Erasure removes a person's data from run records, run folders, index lines, front desk items, memory and knowledge.
11. A rotated secret, the memory key included, is used within 5 minutes without a redeploy.
12. `baori build` refuses an image with model weights and warns on size.
13. `baori deploy --target aws` ships a signed image to an Egret-created setup with the customer's own credentials.
14. Pause, stop and emergency stop behave as the B7 table with Egret unreachable.
15. A waiting caller gets the answer within 25 seconds, or "accepted" with a way to follow; an MCP client completes a task by polling.
16. The scale test fails on a hidden dependency, a repeated action and a lost early ticket answer.
17. **New:** with no process running, an approval reminder, an agent schedule and a knowledge sync each fire from the wake scheduler.
18. **New:** 200 parallel runs never overspend one month budget.
19. **New:** memory recall and remember, and knowledge search by words and by meaning, work over the Data API, including the first request while Aurora resumes.
20. **New:** a sync over a large test source runs as a "for each" run in slices with checkpoints, survives a forced restart, and shows on the living view with its budget line.
21. **New:** the three knowledge tech debts and record correction (section 8.8) pass their checks.

**Today (change 01M7YRSJ3006C4YRC6KKZX16VW, 21 November 2026):** test 13 passes on Floci (`TestDeployTargetAwsAcceptance13`), test 15 is `TestNoCallerTimesOutSilently` at the 25 s cap, and test 17 passes on Floci with the runtime process stopped (`TestB9aWakesFireWithProcessStopped`). Real AWS stays open for each.

**Phase H**

27. A waiting entry is unreadable by every agent until approved; undo restores the previous version.
28. Momo proposes a lesson with evidence; a person approves 8 of 10; knowledge lessons go live after the checks; agent lessons become tickets with their cases attached.
29. No lesson names a person; no lesson widens a permission or budget.
30. The picture files happenings from two connected tools as one thing; a stuck thing is flagged; a happening with no agent is counted.

---

## 12. Open items

### 12.1 Baori

| #   | Item                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | Needed before                  |
| --- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------ |
| O1  | Closed on 19 November 2026: the loop shapes are `each` and `reduce` (D-01M7SER1B63SBDM2CANXG9PSDH); a slow tool gets its ticket in `run(input, { ticket })` and `run.ticket()` is dropped (D-01M7Q8MN8KGC4SSQXW7TCZ3NQG)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | B8, B13                        |
| O2  | Results of the store spike A1                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | Phase B storage work; Egret F4 |
| O3  | VERIFY how fast DynamoDB removes expired items. Procedure: `TestSandboxDynamoTTLLag` (build tag awssandbox, item A6 of docs/drivers/aws.md) writes three items that expire a minute later, polls every minute until the sweep removes each one, and passes when every item is gone within 48 hours and the desk never returned an item at or after its expiry. Floci dry run: a largest lag of 60 seconds, which is the emulator's sweep, not AWS's. Sandbox run on AWS: pending, with no number yet, recorded as TD-01M80CEXNXVWV4EV8KP4B9Z06P (D-01M80CBH4J09MYD2MRJ2XPSC8W). The lag decides nothing: the desk checks each item's own expiry on every read, and an expired item the sweep has not removed reads as absent (`TestExpiredButUnsweptItemsAreAbsent`) | AWS driver                     |
| O4  | VERIFY each later cloud's capability answers                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         | Each later driver              |
| O5  | VERIFY which MIT emulator covers the needed services                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | Layer 2                        |
| O6  | Closed on 22 November 2026: cosign, with one simple-signing format for baori build and baori ship (D-01M8057RKY0KHRJZGKV8RNV1J4). `imagesig.CheckImage` is the one check; an image pushed to a local registry is signed and verified by digest, and an unsigned image, a tampered digest, a tag-only reference and a wrong key are refused (`TestAPushedImageIsSignedAndVerifiedInTheRegistry`, `TestRegistryRefusesUnsignedTamperedTagOnlyAndWrongKey`)                                                                                                                                                                                                                                                                                                             | E2                             |
| O7  | Closed on 22 November 2026: wake claims, repeats, webhook de-duplication and rate limits live on the front desk on one server and on the DynamoDB desk on AWS. Every desk refuses a key with an empty tenant, the guard scopes every item under the run's tenant (`BAORI_TENANT`, default "default"), and an expired item reads as absent whatever the sweep lag (O3)                                                                                                                                                                                                                                                                                                                                                                                                | B21 on AWS                     |
| O8  | Closed on 24 November 2026: Aurora Serverless v2 resumes in 18.7 seconds on the first Data API statement (A2 of docs/drivers/aws.md, one run in eu-west-3 by `TestSandboxAuroraResume` from a cluster paused at capacity 0), inside the store's 35 second budget, which stays. The first run on 23 November 2026 found that real AWS names the resuming error in the `x-amzn-ErrorType` header, which the store now reads (`TestTheRealAWSResumingAnswerIsRetriedUntilTheStatementRunsOnce`)                                                                                                                                                                                                                                                                         | AWS driver, Data API store     |

### 12.2 The Business Brain (ruled before Phase H)

| #   | Decision                                                                                                   | Recommendation                                                                                                          |
| --- | ---------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| H-1 | Build piece 1 "See" (picture, inputs, measures, problems, first board, weekly brief) with the picture      | Ruled 21 November 2026: yes (D-01M804CYWCSSZZMPNCRX7W82SW, D-01M804DFECDR5Q40VESC8T30QP)                                |
| H-2 | The picture holds eight kinds of thing with one small record each                                          | Ruled 21 November 2026: yes (D-01M804D0BTDHNZV2VWP6311C5X, D-01M804E5NWEQYR0DA45C148TZM)                                |
| H-3 | The six things a business changes (inputs, doors, measures, problems, plays, boards) are the whole surface | Ruled 21 November 2026: yes (D-01M804D1S4H6YWGZCNEBP3GVG6, D-01M804E71Z171104N1H374T0T4)                                |
| H-4 | The Brain is built almost entirely as code                                                                 | Ruled 21 November 2026: yes (D-01M804D35EW783QHK5PRYFWQQD, D-01M804E8F6M9YE609ZR1H1PGQM)                                |
| H-5 | The Brain's settings live on the customer's side and are only shown in Egret                               | Ruled 21 November 2026: yes (D-01M804D4J3276TM96P7MKQNHVS, D-01M804E9VS1S3MWM4M52ND3BTC)                                |
| H-6 | The Brain's doors use Egret's permission snapshot; its approvals use the one inbox                         | Ruled 21 November 2026: yes (D-01M804EBAS8HWT7CFSTHFED9ZA, D-01M804D5Z989QM64DTFEH2E5KN)                                |
| H-7 | The pass, floors, free hand, marketplace and outside door stay after launch unless moved                   | Ruled 21 November 2026: yes (D-01M804D7BEA2ZJCS6ZJ36Q6D5N, D-01M804ECPVTZK6ECFZQJXTYYX9)                                |
| H-8 | Free and paid split (a simple Brain in the example free; the full Brain paid)                              | Ruled 21 November 2026: deferred, not built in this change (D-01M804D8RKWKJZ0FMZ3MYJMZYH, D-01M804EE5BDMZM6JE0EPQV76MA) |
| H-9 | "Baori runs Baori" as a public page                                                                        | Ruled 21 November 2026: deferred, not built in this change (D-01M804DA49FV3MR95G82CS65SJ, D-01M804EFHY0AX34CV6EWCE9HV5) |

### 12.3 Momo (ruled before Phase H)

| #    | Question                                                                                             | Recommendation                                                                                                                      |
| ---- | ---------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| M-1  | How Momo learns a ticket's change shipped                                                            | Ruled 21 November 2026: The lesson id travels with the ticket (D-01M804FB1Z9REWXV6NAD9FN6W1)                                        |
| M-2  | What a connection must offer to be a home for learned knowledge; whether memory gets the same choice | Ruled 21 November 2026: Store, list and update a document; memory stays in the run database at first (D-01M804FCE6AHGFYERX9PMWJH8H) |
| M-3  | Defaults: schedule, share of budget, surprise thresholds                                             | Ruled 21 November 2026: Weekly; a capped share of each agent's budget; all signals on (D-01M804FDX9N331RMSH0D4N6WVR)                |
| M-4  | Which runs count as "ended well" for the kept good cases                                             | Ruled 21 November 2026: Finished, passed checks, no person stepped in (D-01M804FFBQB6H5DX2ZN93RT9B9)                                |
| M-5  | Where the inbox lives and what Egret shows                                                           | Ruled 21 November 2026: The console, beside approvals; Egret shows counts (D-01M804FGR2XCNG5E06N3PWY81Y)                            |
| M-6  | Who may tune "surprising" per agent                                                                  | Ruled 21 November 2026: Settings rights, in config (D-01M804FJ5YZ1DH3CQKXJ592RG0)                                                   |
| M-7  | How a refused lesson is remembered so it is not proposed again                                       | Ruled 21 November 2026: A refused record with its reason, matched on evidence (D-01M804FKJJG69MBADJ6E66HH8P)                        |
| M-8  | Price and which plans include it                                                                     | Ruled 21 November 2026: deferred, not built in this change (D-01M804FMYWK6MJCHX5GPSPB4PQ)                                           |
| M-9  | Open source or built package only; usable without Egret                                              | Ruled 21 November 2026: Built package, licence-checked; hooks open (D-01M804FPBCE57TP6NT4E6W2FSC)                                   |
| M-10 | The guards on the rewrite (H2)                                                                       | Ruled 21 November 2026: yes (D-01M804FQTG8CMX3144RGYTVM0G)                                                                          |
| M-11 | Trademark check on "Momo"                                                                            | Ruled 21 November 2026: noted only, still open until before any public use (D-01M804FS6ED4WEVD1E17TBRSQJ)                           |

---

## 13. Parked by Haider (do not build)

- A coding workspace (git branch as saved state, a container as hands) for hours of code editing.
- Batch model pricing and a shared waiting service.
- A pull option for the gate.
- Anything Kubernetes, and "use my cluster".
- Bedrock embeddings (after launch, Ruled M3).
- Memory key rotation, mem0 / Zep / Letta import and export, "memory must beat no memory" evals (needs an eval runner), MCP resources as a knowledge source: after launch.

---

## 14. Sources

**Project documents:** "Baori design: runs, waiting, big work, storage and deployment (17 Nov 2026)"; "Egret design: managed infrastructure in the customer's own cloud (17 Nov 2026)"; "Memory and knowledge: what is built, how it runs with Egret, what is left (17 Nov 2026)"; "Memory and knowledge contracts (L4, agreed)"; "Learning loop: from runs to better agents (concept, 11 Nov 2026)"; "Business Brain: design document (v1, 17 Nov 2026)"; "Business Brain: Baori and Egret together (17 Nov 2026)".

**Baori repository (`3c78e4e`):** `docs/launch-scope.md`, `docs/design/memory-and-knowledge.md`, `docs/design/learning-loop.md`, `docs/decisions-during-build.md`, `docs/instructions/store/README.md`, `docs/modules/knowledge/`, `docs/modules/guard/index/summary.md`, `docs/instructions/tech-debt/`, `runtime/internal/engine/expiry.go`, `runtime/internal/engine/engine.go`, `runtime/internal/plan/step.go`, `runtime/internal/server/sse.go`, `runtime/go.mod`, `packages/baori/src/cli/main.ts`.

**Egret repository (`055d597`):** `docs/progress.md`, `docs/build-plan.md`, `docs/decisions/2026-11-12-memory-knowledge-and-picks.md`.
