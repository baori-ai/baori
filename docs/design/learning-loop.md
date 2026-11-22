# The learning loop: from runs to better agents (concept)

Raised by the owner on 11 November 2026 during the design of the memory and knowledge contracts, and shaped over the two days that followed. Last updated 12 November 2026.

**Status: a concept, agreed in shape. It is not a numbered decision. Nothing is built and nothing is scheduled.** The contracts in `docs/design/memory-and-knowledge.md` reserve the hooks it needs (rule 16 there, and section 6.10), so nothing has to be redone when it is scheduled. On 17 November 2026 the owner scheduled it: the learning hooks, Momo and the Business Brain picture are Phase H of [the remaining build](remaining-build.md), built before launch, at the end; build from that document where it differs from this page. The stress test and the competitor research behind it are kept in the design project, not in this repository.

**How to read this page:** each part says whether it is the owner's own statement or a proposal that the owner did not object to. Only the owner's statements are settled.

## 1. The idea in one line

Memory stores what happened. Learning changes what the agent does next time, and it should make the prompt shorter, not longer.

A new employee keeps a notebook; that is memory. The company only gets better when someone reads last week's cases and improves the handbook, the checklist and the rules. That someone is an agent of its own, which can be switched on for any agent.

## 2. In the owner's words

- "More context is also not good, not for cost and efficiency."
- "Recording the records is [only] data."
- "What I want to do to make it learning, from every run we learn something and make the context smarter, better by time, kind of mapping the whole business model bit by bit, every run teach and make the model strong, but that is an agent itself which is enabled for any agent (business intelligence)."
- "Lesson with reason, rationale and data behind it." "Always approved by a person."
- On whether "100 agents" means one company or many: "One business of course."
- "We need to make sure that the loop becomes not only the knowledge, but improving the agent itself and deploying."
- "When we do the consolidated finding, then it can check basically all the agents again, and suggest what we can improve, because let's say we learn from 80 agents, but we need to improve 20 others, or create a new agent, or we need to remove anything."
- "There can be multiple layers of memory and knowledge. One memory can be shared across agents, or one knowledge base can be shared across agents. And then an agent can have its own memory as well."
- On building the change automatically after approval: "Building it based on approver is huge. This means we need to have everything online. I would still leave to the developers. Basically, they get a brief what needs to change, and it can go to the Claude Code on the developer's desktop, or it can go to a Jira ticket. Going into the Jira ticket makes more sense. So per agent, they are going to approve. Let's say there are 10 things they can approve. They're going to approve one by one. 8 out of 10. And then based on that and their connected system, they can create a ticket. And everything else follows how the development and going to production follows. For now, I think that is a good journey."
- On the two paths of an approved lesson (knowledge and memory take effect at once, agent changes become a ticket): "Both are right."
- On where learned knowledge is stored: "Default to the server I agree but they can change to google drive as well." And right after: "Not literally only google drive but any connection."
- On what to take from competitors: "Yes add all, good ones."
- On setup: "But I do not want this become hours of setup. Max 5 mins, click click done."
- On whether the five-minute rule also holds for memory and knowledge: "Yes memory and knowledge, no config, you [...] start using it, but you can configure any driver and go complex RAG, sync etc."
- On consent for observing staff decisions: "Consent is there, not our. If they turn it on they are doing that, not us."
- On whether the learner may rewrite knowledge (12 Nov, 10:59): "[As with] creating a ticket, out of 10, 8 are agreed, then you rewrite using AI, and maybe the same agent, making sense and where to put, after all 8 are considered well."
- On whether the written result goes live at once (12 Nov, 11:01): "A: because when a person is approving it, then basically he agrees to go live."
- On what "better" is measured against (12 Nov, 11:08): "Start from B, but if they connect a system then C as well, so C is optional to make it more smart, but we always start from B."
- On whether a lesson may name a person (12 Nov, 11:26): "A, never a name."
- On whether one signature is always enough (12 Nov, 11:28): "We are working with roles and permission, and that will also be permission based, so yes one person is enough because he would have the permission."
- On how it is sold and built: "It is going to be an extra agent that they are going to pay extra for. It's basically another module that they can get with the higher subscription for free, but for the lower subscription they're gonna pay. And it is our own agent built in the same way."

## 3. The ladder (the owner)

| Level | What it is                                                                                                               |
| ----- | ------------------------------------------------------------------------------------------------------------------------ |
| 0     | The foundation: a knowledge base and memory, both already approved                                                       |
| 1     | Raw data: every run, recorded as it happened                                                                             |
| 2     | Each agent learns from its own data, using the knowledge and memory. Every lesson is backed by data, rationale and logic |
| 3     | Learning across many agents (for example 100), built from the lessons of level 2                                         |
| 4     | Consolidation of the lessons, together with data and memory                                                              |
| 5     | A proposal presented to a person                                                                                         |
| 6     | When the person approves, it becomes knowledge or memory                                                                 |

Level 6 feeds level 0, so it is a loop: each round starts from a better base.

## 4. The fixed rules (the owner)

1. **A lesson never comes without its evidence:** its reason, its rationale and the data behind it.
2. **A person always approves.** Nothing applies itself.
3. **One business.** The loop learns across the agents of one business, on that business's own server. It never learns across companies.
4. **The loop must end in a better agent, deployed.** Knowledge alone is not enough.
5. **Consolidation reviews the whole fleet,** including agents that taught it nothing, and may propose to improve, to create or to remove.
6. **Approval is per agent, one proposal at a time.** Ten proposals for an agent are ten separate decisions; eight may be approved and two refused.
7. **Developers build the change.** An approved proposal becomes a brief of what needs to change, sent as a ticket to the business's own connected system (Jira is the natural home), or handed to Claude Code on the developer's desktop. From there the team's normal development and release process applies. The loop does not build or deploy by itself, so nothing new has to be online.
8. **Two paths after approval.** A lesson that changes what the agent knows (knowledge or memory) takes effect at approval. A lesson that changes the agent itself becomes a ticket.
9. **Learned knowledge lives on the business's own server by default.** The business can change that home to any connection it has. Google Drive is one example, not the only one.
10. **The learner is a paid module.** It is included in the higher subscriptions and is a paid extra on the lower ones.
11. **The learner is our own agent, built the same way** as any agent a customer builds with Baori.
12. **The hooks are free, the learner is paid.** What the learner plugs into stays in the free, open framework.
13. **Setup takes five minutes at most.** Click, click, done. Never hours.
14. **Consent is the customer's.** Whoever switches the learner on is responsible for any consent their own organisation needs, for example from a works council. It is their decision and their duty, not ours.
15. **Memory and knowledge need no configuration to start.** You start using them at once. Any driver can be configured later, as deep as the business wants: full RAG, sync and more.
16. **Approve first, then write.** A person approves the lessons one by one. After that, AI (possibly the same learner agent) considers all the approved lessons together, makes sense of them, decides where each belongs and writes them into the knowledge. It mirrors the ticket path: approval comes first, the build comes after.
17. **"Better" always starts from the agent's own measures,** and real outcomes from a connected system are added when the business connects one.
18. **Never a name.** A lesson never names, counts or ranks a person. Its evidence shows the role, such as "support lead", and how many different people the pattern came from.
19. **Approving a lesson is a permission, and one signature is enough.** Whoever holds the permission may approve. There is no second signature, because holding the permission is what makes the person the right one to decide.

## 5. How the loop runs, up to the proposal

Steps 1 and 2 include a proposal from the design session (code chooses what is worth learning from). The rest follows the owner's ladder and rules.

1. **Watch.** Every run is already recorded. Code counts and compares at zero tokens.
2. **Notice surprises.** Code picks the runs worth learning from: a failure, a hand-over, a fallback, an approver who changed a value, a low score. AI reads only those.
3. **Each agent learns (level 2).** The learner writes one small lesson per finding, with the runs it came from.
4. **Up to learn (levels 3 and 4).** Lessons from all agents are consolidated to find what is true. A pattern several agents found on their own is stronger evidence than one agent's guess.
5. **Down to improve.** Each consolidated finding is checked against every agent and split into one proposal per agent it affects. A pattern learned from 80 agents may lead to proposals for 20 others.

### What "better" means (ruled by the owner, 12 Nov 2026, 11:08)

> A lesson is better when more runs succeed by the agent's own success criteria, without costing more and without being less safe.

- **Always the start (B):** the agent's three numbers (does it work, what does it cost, is it safe) plus the agent's own success criteria, which the manifest already holds. No setup.
- **Added when the business connects a system (C):** real outcomes, such as a ticket reopened, a refund disputed or a customer who came back. Optional, and it makes the measure smarter. It is never required to begin.

Why a fixed measure is needed: the learner learns from friction (failures, hand-overs, corrections), so without one, less friction would look like success even when the answers got worse.

Proposed in the design session: every lesson says which number it expects to move, and after it goes live it is measured against that. If the number does not move, or cost or safety get worse, the lesson is reported with its undo.

## 6. The journey after the proposal (ruled by the owner, 11 Nov 2026, 22:30)

| #   | What happens                                                                                                          | Who                                              |
| --- | --------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------ |
| 1   | The proposals are listed per agent, each with its reason and data                                                     | The learner                                      |
| 2   | A person approves or refuses them one by one                                                                          | A person                                         |
| 3   | Each approved proposal that changes the agent becomes a brief: what needs to change and why, with the cases behind it | Automatic                                        |
| 4   | The brief is created as a ticket in the business's connected system, such as Jira                                     | Automatic, through the business's own connection |
| 5   | A developer picks up the ticket and makes the change, with Claude Code on their desktop or by hand                    | Developer                                        |
| 6   | Testing, release and deployment follow the team's normal process                                                      | The team                                         |

What this replaces: an earlier proposal in which the approved lesson was built, tested and deployed automatically. the owner's reason: it would require everything to be online, and it is too big. The question of whether deployment follows on its own or needs a second signature therefore no longer exists.

Proposed in the design session, not yet confirmed:

- **The brief is written for both readers:** a developer can act on it, and it can be pasted into Claude Code as it is. The cases behind the lesson are attached as ready-made test cases.
- **The lesson's id travels with the ticket,** so that when the change ships, production can be measured against what the lesson promised, and the lesson marked proven or failed.
- **Creating the ticket is an ordinary write through a connection** (Jira, GitHub issues, any connected system), so it is fenced and logged like every other write.
- **With no ticket system connected,** the brief is shown on the console to copy or download.

## 7. What an approved lesson changes (the two paths, confirmed by the owner)

| The lesson changes                                    | After approval                                                                |
| ----------------------------------------------------- | ----------------------------------------------------------------------------- |
| What the agent knows: a knowledge page, a memory fact | Takes effect at once, as a new version. It is data; there is nothing to build |
| How it is instructed: a skill or prompt               | A ticket for developers                                                       |
| How it works: a rule, a gate, a step in the flow      | A ticket for developers                                                       |
| How it is set up: a cheaper model, a different limit  | A ticket for developers                                                       |
| How it is tested: a new eval case                     | A ticket for developers                                                       |

### How approved knowledge lessons are put in place (ruled by the owner, 12 Nov 2026, 10:59)

Approval and writing are two separate moments.

1. **The person approves the lessons,** one by one. Eight of ten, for example. The signature covers what each lesson says.
2. **Then AI writes them in.** It looks at all the approved lessons together, makes sense of them, decides where each one belongs, and writes them into the knowledge. This may be the same learner agent.

This replaces an earlier proposal that the learner may only add, edit or remove one entry at a time.

The risk to guard against, from research on self-improving context (ACE): a model that rewrites accumulated knowledge can quietly drop what was there. Guards that cost the person nothing (proposed in the design session, not yet confirmed):

- **Only the learned knowledge is rewritten.** Connected documents that people own are never edited.
- **Code checks the result against the signatures.** Every approved lesson must be findable in the new version. Nothing that was there before may disappear unless an approved lesson said so. A refused lesson must not appear.
- **The proof runs again** on the written result: the cases behind the lessons and the kept set of good cases.
- **If a check fails, nothing is lost.** The approved lessons are added as plain separate entries instead, and the failed rewrite is reported.
- **Every write is a new version** with one-step undo.
- **The approver gets a short summary:** where each lesson was placed.

**The written result goes live at once when the checks pass (ruled by the owner, 12 Nov 2026, 11:01).** The person does not confirm the final text in a second round. the owner's reason: by approving, the person has agreed that it goes live. The checks, the summary of where each lesson went, and the one-step undo come with this ruling; the detailed list of checks above stays a proposal for the design of the learner.

Why this keeps context small: each lesson goes to the cheapest place that works. A rule in code costs zero tokens per run. A fact about a subject costs a few. A knowledge page costs tokens only when it is relevant. The best outcome is an AI step that graduates to code, so the agent gets cheaper with age.

## 8. The fleet review: four kinds of proposal

Improve, create and remove are the owner's. Merge or split is a proposal from the design session.

| Proposal       | Example                                                                                   | The evidence behind it                                       |
| -------------- | ----------------------------------------------------------------------------------------- | ------------------------------------------------------------ |
| Improve        | "These 20 agents also draft replies; the lesson about shipping costs applies to them too" | Learned from 80, matched to 20 that do the same kind of work |
| Create         | "40 percent of hand-overs to finance ask for an invoice copy; an agent could do this"     | Counted hand-overs, with the cases attached                  |
| Remove         | "This agent ran twice in 90 days" or "nobody has used this permission in months"          | Usage and cost numbers                                       |
| Merge or split | "Two agents do the same job" or "one agent does three"                                    | Overlap in what they touch                                   |

Remove covers more than whole agents: a step, a permission, a stale knowledge page, a memory nobody reads.

Proposed in the design session:

- **Matching is code, not AI.** Every agent already declares what it does and touches (manifest and plan). Finding which agents a lesson applies to is a comparison of tools, kinds of step, knowledge and subjects. AI reads only the short list.
- **A removal shows who depends on it:** other agents that call it, the ways in that point at it.
- **A short ranked list, not a flood:** the top few by expected gain.

## 9. Layers of memory and knowledge

Raised by the owner; the answer is a proposal from the design session, built on the memory design (memories and knowledge sets are granted per agent in the manifest).

| Reach              | Example                                | Who may use it               |
| ------------------ | -------------------------------------- | ---------------------------- |
| One agent          | The refund agent's own notes           | Only that agent              |
| A module           | What the support team's agents share   | Agents in that module        |
| The whole business | Policies, the glossary, customer notes | Any agent that is granted it |

- **The manifest decides.** Each agent lists what it may touch, with read and write separate.
- **Where the file lives shows the reach:** the agent's folder, the module's folder or the shared folder. An agent's own memory cannot be granted to another.
- **Nothing merges silently.** An agent sees each set by name, and every knowledge result says which set it came from.
- **The layers map onto the ladder:** a lesson one agent learned lands in that agent's layer; a lesson many agents found lands in the shared layer.

## 10. Where knowledge lives: connected and learned

**Note, 12 November 2026:** the knowledge contract has since been ruled (`docs/design/memory-and-knowledge.md`, section 6). Where a proposal in this section differs from it, the contract is right. Two things it settled: one knowledge set takes many sources at once, and everything that comes out of knowledge is untrusted, approved lessons included.

There are two kinds of knowledge, and the agent sees both, each named.

**Connected knowledge** is what people own and edit in their own tools.

- The owner's premise: a business that connects Google Drive keeps updating its Google Drive. The connected system stays theirs and stays the truth.
- Proposed in the design session: we follow their changes on a schedule and on demand. A changed document is read again; a deleted one disappears from the search. We do not edit their documents.

**Learned knowledge** is what the loop adds after approval.

- Ruled by the owner: it is stored on the business's own server by default (the same database the agents already run on), and the business can change that home to any connection it has. Google Drive was the example, not the limit.
- Proposed in the design session, for the default home: it is a knowledge set like any other, named "learned". The console shows it as a list: what was learned, the reason and data, who approved it and when. An entry can be edited, switched off or taken back to an earlier version.
- Proposed in the design session, when the home is a connection: we write only into the place the business picks for it (a folder, a space, a bucket); everything else there stays untouched. Each learned entry is a document that carries its reason, its data and who approved it. From there it is read like any other connected document, and people can edit it where they already work.

**A lesson that says a connected document is wrong or outdated** (proposed in the design session): it becomes a task for the document's owner, like the developer ticket. Until the owner fixes it, the correction sits next to the document, pointing at it. When the fixed document syncs, the correction retires.

**Must knowledge be RAG?** Raised by the owner; the answer is a proposal from the design session, settled since in the knowledge contract. Memory is not RAG: it is a small record, looked up exactly. For knowledge, the rule is that an agent asks a question and gets passages back, each with its source; how the passages are found sits behind that. So search over documents is the default engine, not the definition.

| Situation                                                      | What happens                                                   |
| -------------------------------------------------------------- | -------------------------------------------------------------- |
| Documents live somewhere (Drive, a folder, S3)                 | The business connects it; we build the search on their server  |
| The knowledge is tiny, like a two-page policy                  | No search; the agent reads it whole. Cheaper and more accurate |
| The business already has a search (Elastic, a vector database) | They connect that; we ask it instead of building our own       |

## 11. What it learns, bit by bit

- **The words:** what products, plans and teams are called here.
- **The real rules:** what approvers accept, change or refuse. Their corrections are the best teacher there is, and Baori already records the proposed and the approved value side by side.
- **The exceptions:** where runs break and why.
- **The flow of work:** who hands what to whom, and how often.

Together that is a map of the business, built from real runs and owned by the business.

## 12. Doors it opens

- **Agents that improve every week,** with a chart to prove it: cost down, reliability up.
- **Every lesson readable,** with its source and who signed.
- **The next agent finds itself.** A count of hand-overs is a discovery brief with numbers.
- **A new agent starts smart.** It inherits what the others learned.
- **The business map belongs to the customer,** on their own server, which makes "your server, not ours" matter more.
- **A paid module** (ruled by the owner, section 16): included in the higher subscriptions, a paid extra on the lower ones. Egret shows counts and status only; the content is drawn by the customer's runtime.
- **It fits how teams already work:** the loop ends in a ticket, so no team has to change its development process to use it.

## 13. Guard rails

The first is the owner's rule. The others are proposals from the design session.

- **Lessons are proposed, never applied silently.**
- **A lesson can never widen permissions or budgets, or lower a threshold** (the same rule as self-healing, decision 22).
- **Lessons are about the business, not about persons.** The learner works on data with personal details replaced (decision 35.3).
- **The learner is itself AI, so it has a budget** and reads only what code selected.
- **Lessons learned from outside text stay marked** until a person signs them.

## 14. How it fits earlier decisions

| Decision                                       | Fit                                                                                                                                                                                     |
| ---------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Governing principle, more code less AI         | Code watches and matches; AI only writes the lesson. A lesson that turns an AI step into code is the principle applied over time                                                        |
| 22, production agents never rewrite themselves | Stronger than before: the loop stops at a ticket, and a developer makes the change. Knowledge and memory are data, so a lesson that only changes them is not the agent rewriting itself |
| 24, skills are versioned with evals            | A lesson that changes a skill arrives as a ticket and ships as a new skill version with its evals                                                                                       |
| 35, evals and cost                             | The three numbers per agent show whether a shipped lesson helped                                                                                                                        |
| 36, the agent inventory and evidence           | The fleet review is the inventory put to work; every change has a source and a signature                                                                                                |
| 46, connections as the one reusable concept    | A knowledge source, the home for learned knowledge and the ticket system are all connections the business already has. One connection can serve more than one of these roles            |
| L1, connectors                                 | The ticket is created through a connection                                                                                                                                              |
| Data boundary                                  | Everything stays on the customer's server or in the business's own systems, by its own choice. Nothing reaches Egret except counts and status                                           |

## 15. What the L4 contracts must reserve for it

Proposed in the design session, so the loop can plug in later without changing the contracts:

1. **An entry can be learned.** Knowledge and memory each record where an entry came from: written by a run, brought in by a person, or learned, with the lesson's evidence and who approved it.
2. **An entry can be waiting.** A proposed entry exists, but no agent can read it until a person approves.
3. **Entries have versions,** so an approved lesson can be undone.
4. **A knowledge set has a home,** which is the server by default and can be any connection.

## 16. How the learner is sold and built (ruled by the owner, 11 Nov 2026, 22:53)

- **It is an extra agent, a module of its own.** Higher subscriptions include it; lower subscriptions pay extra for it.
- **It is our own agent, built in the same way** as any agent a customer builds with Baori.
- **The hooks stay in the free framework; only the learner agent is paid** (the owner, 22:56: "Agree"). The hooks are those of section 15 (learned entries, waiting entries, versions, the home of a set) and the proposals inbox. This keeps the free framework whole and lets others build on the same hooks.

**Its name is Momo** (ruled by the owner, 12 Nov 2026, 12:18: "Momo it is"). Where this page says "the learner", it means Momo.

- The test the owner set for the name: it works in the sentence "my .... has given me some suggestions", it is fun and familiar, it leaves the credit with the person, it is not a role or a name a real colleague could have ("like Junior, who is Junior?"), and it has four letters. A made-up word was allowed.
- Turned down on the way: Heron, Monsoon, Owl, Mentor, Coach, Intern, Rookie, Apprentice, Nerd, Junior, Butler, Falcon, Genie ("nice", but not chosen), Minion, Elephant, Dragon, Unicorn, Wizard, Sidekick, Loep, Zing, Tada, Kudo, Jadu, Mubo, Nobe, Bolo, Muze. the owner's own Muse, Mobe and Bob were dropped because Meta, a scheme shut down by the US regulator, and IBM already carry those names.
- Checked by web search only: a small AI scheduling assistant called Momo exists. No trademark check has been done; that is still to do before the name is used in public.

What follows from that (proposed in the design session, not yet confirmed):

- **It shows its own permission slip.** Like every Baori agent it has a manifest, a budget and a place on the living view, so a customer sees exactly what the learner may read and write before switching it on.
- **Its proposals are approvals.** The proposals inbox is the approval inbox the console already has.
- **It is the first agent we deliver the way decision 21 describes:** built by one party, running on the buyer's own server, under the buyer's company. That needs the licence check decision 21 reserved, so the module runs only where it is paid for.
- **The customer's own model keys pay for its tokens,** because it runs on their server. Its budget is visible and capped like any agent's.
- **What was learned stays the customer's.** If a subscription ends, the learner stops, but approved knowledge and memory remain on their server (the runtime never deletes because of a plan).
- **The Egret brief is not changed by this page.** It will need the module added to the plans when this is scheduled.

## 17. What we take from the market (adopted by the owner, 11 Nov 2026, 23:18: "Yes add all, good ones")

From the competitor research kept in the design project, where each item's source and the full comparison are recorded.

| #   | What we take                                                                                                                                                                               | Learned from              |
| --- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------- |
| 1   | **Proof travels with the proposal.** The lesson is replayed on the case that exposed it and on a kept set of good cases. The approver sees the result and the exact difference             | Decagon                   |
| 2   | **Rules before it starts.** Brand voice, policies and off-limits topics bind the learner. The manifest's `never` list is the first source                                                  | Decagon                   |
| 3   | **More signals, grouped into named issues.** Besides failures, hand-overs and corrections: cost and speed anomalies, failed checks, negative feedback, questions outside the agent's scope | LangSmith Engine          |
| 4   | **"This AI step can become a rule" as its own kind of lesson,** with the expected saving                                                                                                   | Microsoft Copilot Studio  |
| 5   | **The human's answer as the first draft.** Where the agent failed, look at how a person solved the same thing                                                                              | Intercom, Sierra          |
| 6   | **Contradictions and duplicates as kinds of proposal,** so knowledge stays clean and not only bigger                                                                                       | Intercom                  |
| 7   | **A teach action.** A person corrects one run and it becomes a proposal at once, without waiting for a pattern                                                                             | CrewAI, done properly     |
| 8   | **A success verdict per run and a confidence score per lesson**                                                                                                                            | Amazon AgentCore          |
| 9   | **A weekly health report:** accepted lessons and their effect on one number per agent                                                                                                      | Decagon, Zendesk          |
| 10  | **Versions, a tested copy, and undo** for everything a lesson changes                                                                                                                      | Microsoft, OpenAI, Google |
| 11  | **Ask your runs a question,** in plain language. A later door for the business map                                                                                                         | Sierra                    |

What we avoid, for the same reasons:

- **Silent learning:** memory edited by a model with nobody signing.
- **Promotion without a person.**
- **Going live without proof.**
- **Learning that makes the prompt longer.**
- **A report that ends in a dashboard.** A finding without a next step is not a loop.

One limit on item 1 that follows from rule 7 (developers build the change): for a lesson that changes knowledge or memory, the proof is a replay with the new entry. For a lesson that changes the agent itself, nothing can be replayed before it is built, so the proof is the failing cases attached to the ticket as tests.

## 18. Setup in five minutes

**Ruled by the owner (11 Nov 2026, 23:18):** setup takes five minutes at most. Click, click, done.

How that is kept (proposed in the design session). The rule behind it: nothing is asked that can be worked out, and every setting has a default that can be changed later but never has to be.

The three clicks:

1. **Switch it on,** for one agent or for all.
2. **Confirm what it found:** the agents, who approves for each, and where tickets go.
3. **Done.** It reads the history that already exists and shows its first proposals.

Where everything it needs comes from, without a question:

| It needs                          | It comes from                                                                                                                                                                                  |
| --------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The agents and what each one does | Their manifests and plans                                                                                                                                                                      |
| What "better" means               | Each agent's success criteria, and the three numbers every agent already has: does it work, what does it cost, is it safe                                                                      |
| The off-limits rules              | Each manifest's `never` list and data rules                                                                                                                                                    |
| Who approves                      | Whoever holds the permission to approve lessons (rule 19). Proposed in the design session: the owner and approver roles that exist already hold it from the start, so nothing has to be set up |
| Where tickets go                  | The ticket connection the business already has; the console when there is none                                                                                                                 |
| Where learned knowledge lives     | The server                                                                                                                                                                                     |
| The kept set of good cases        | Built by code from past runs that ended well without a person stepping in, and kept up to date by itself                                                                                       |
| The signals and their thresholds  | Defaults, all on                                                                                                                                                                               |
| Its schedule and budget           | Weekly, with a capped share of the agent's own budget                                                                                                                                          |
| A model                           | The one the business already uses                                                                                                                                                              |

What stays optional, for later and never for setup: extra guidance in words, outcome signals from business systems, a different home for learned knowledge, tuning what counts as a surprise. In line with the rule the owner set for Egret, these live in config with sensible defaults and do not clutter the screen.

### The same rule for memory and knowledge (ruled by the owner, 11 Nov 2026, 23:22)

No configuration to start. Depth is there for whoever wants it, by configuring a driver.

How that looks (proposed in the design session):

|           | Start at once                                                                                        | Go deeper, only if wanted                                                                                                                          |
| --------- | ---------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| Memory    | Write a memory class and use it in a flow. It is stored in the application's own store               | Point a memory at another driver                                                                                                                   |
| Knowledge | Put files in the project's `knowledge/` folder. They are searchable at once, by keyword, with no key | Connect a source and choose how often it syncs. Turn on embeddings, reranking and chunking settings. Or connect a search the business already runs |

Two things keep the two ends compatible:

- **The agent's code does not change when the driver does.** The agent asks a question and gets passages with their source, or recalls a record. What sits behind that is configuration.
- **The one line that remains is the permission, not configuration.** An agent still lists the memories and knowledge it may touch in its manifest, and the make command writes that line.

What five minutes does not cover, because it is not setup: buying the add-on. Any consent the organisation needs before a system may observe its staff's decisions is the customer's own matter (rule 14), not a step of ours.

Proposed in the design session, to keep that line clear: the switch says in one sentence that the business is responsible for any consent it needs, and the terms say the same (wording for the lawyer). Separately, lessons never name or rank a person (ruled by the owner, 12 Nov 2026, 11:26; rule 18). That is our own design choice, and it also makes the customer's consent easier to get. Who approved what stays in the audit log, for anyone with the right to see it; a lesson does not repeat it.

## 19. Open questions

1. How the loop learns that a ticket's change has shipped, so it can measure the result (proposed: the lesson id travels with the ticket).
2. What a connection must be able to do to serve as a home for learned knowledge (store a document, list them, update one), and whether learned memory has the same choice of home.
3. ~~What the learner is called.~~ Settled: Momo (section 16). Still open: the trademark check.
4. When it is built. Proposed: after launch, with the hooks of section 15 reserved in L4 now.
5. The exact defaults of section 18: the schedule, the share of the budget, and the thresholds for a surprise.
6. Which runs count as "ended well" for the kept set of good cases.
7. Where the proposals inbox lives (the console, next to approvals) and what Egret shows of it.
8. How "surprising" is defined per agent, and who can tune it.
9. How a refused or failed lesson is recorded so the same idea is not proposed again.
10. The price of the module, and which subscriptions include it.
11. Whether the learner's source is open or delivered as a built package only, and whether it can be used without Egret.

### 19.1 Closed on 21 and 22 November 2026 (change 01M804BX743JSRJZK9P7MTRT0E)

Questions 1, 2, 4 to 9 and 11 are ruled, and the hooks and Momo are built; the rulings and their packets are in section 12.3 of `docs/design/remaining-build.md` and in `docs/decisions-during-build.md` under 2026-11-22.

1. The lesson id travels with the ticket (M-1, D-01M804FB1Z9REWXV6NAD9FN6W1).
2. A connection that can store, list and update a document is a home for learned knowledge; memory stays in the run database (M-2, D-01M804FCE6AHGFYERX9PMWJH8H).
3. Built before launch, at the end, with the hooks in Baori (Phase H).
4. The defaults are weekly, a capped share of each agent's budget and all signals on (M-3, D-01M804FDX9N331RMSH0D4N6WVR).
5. Runs that finished, passed checks and had no person step in (M-4, D-01M804FFBQB6H5DX2ZN93RT9B9).
6. The console, beside approvals, and Egret shows counts only (M-5, D-01M804FGR2XCNG5E06N3PWY81Y).
7. Settings rights in config (M-6, D-01M804FJ5YZ1DH3CQKXJ592RG0).
8. A refused record with its reason (M-7, D-01M804FKJJG69MBADJ6E66HH8P).
9. A built package, licence-checked, with the hooks open (M-9, D-01M804FPBCE57TP6NT4E6W2FSC).

Still open: the trademark check on "Momo" (3, M-11, noted only) and the price and plans (10, M-8, deferred).
