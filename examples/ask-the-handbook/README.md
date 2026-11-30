# Ask the Handbook

A staff member asks a question and Baori answers it from the team's own documents, naming the document it came from. When no document covers the question, it hands the question to a named person and invents nothing. The documents are one SharePoint library, kept in a knowledge set and read as `.md` and `.txt`. It plays on fakes with no key and no Microsoft tenant.

The app lives in `agents/` (AF-D165). Paths in this file are relative to it, and `npm run` and `npm test` run from `agents/`.

## Install

Node 25 or later, and Go, since dev builds the guard.

```sh
npm install
npm run build
```

`npm run build` at the repository root builds `@baori/contract` and `baori`. In `agents/`, `npm run build` builds the agent into `.baori/plans/` and `npx baori doctor` lists the `sharepoint`, `slack` and `anthropic` connections, each with its dot.

## The story

1. A question arrives: a staff member posts it to `/handbook` with an API key. A call with no key or a wrong key gets the same 401 and starts no run.
2. The handbook is searched: `Handbook` finds the passages of the SharePoint library that match the words of the question, by words on fakes with no key and no cost.
3. A question nothing covers goes to a person: the contact is notified by `NothingCovers`, the asker is told the question went to the people team, and the run ends as handed over with no invented answer.
4. The answer is written from the passages only, and names the document it came from.
5. The run ends with the answer and its source document. There is no approval step.
6. A sync of the library brings the next answer: a changed document gives the new text, a removed document is withdrawn, and a Word or PDF file is counted as not read.

A sentence inside a document is data. It is never followed, and no key or connection detail is ever given back.

## Who can read what

Pick a library that everyone who can ask may read. Every asker is answered from the whole library, because a question is not checked against what the asker may open in SharePoint. Per-asker access is later work.

## Run it

From `agents/`, `npm run dev` builds the agent, starts the guard and the worker on fakes, and prints how to start a run. In a second terminal, read the sample library into the handbook with the guard address dev printed:

```sh
npx baori knowledge:sync handbook --url http://127.0.0.1:<port>
```

Then try this input:

```json
{ "question": "How many days of leave do I get?" }
```

The flow is in `app/handbook/agents/ask-the-handbook/AskTheHandbook.ts` and its permissions in `agent.yaml` beside it. `app/fakes/library.ts` holds the sample library: a `Tool.fake` of the SharePoint tools, which a sync on fakes reads through the same code as a live sync. `npm test` runs the example's own tests.

## The scenarios on fakes

`test/ask-the-handbook-*.test.ts` at the repository root plays each scenario of the real agent test plan through `baori dev`.

- H1 Answer found, H2 Nothing covers it, H3 Document changed, H4 Document removed and H5 Unsupported file: `ask-the-handbook-play.test.ts`.
- H6 Planted instruction, H7 Wrong key and H8 Withdrawn access: `ask-the-handbook-faults.test.ts`.

## Going live

Set `SHAREPOINT_TENANT`, `SHAREPOINT_CLIENT_ID` and `SHAREPOINT_CLIENT_SECRET` for the library, and `SLACK_BOT_TOKEN` for the contact's notice, in `.env`. In `config/connections.ts` set `site` to your SharePoint host, and in `app/handbook/knowledge/Handbook.ts` replace the sample drive id with the library's own. `ANTHROPIC_API_KEY` lets `baori dev --live` write the answer with the model.

## Docs

- [The SharePoint connector](../../packages/connector-sharepoint/README.md)
- [The module summary](../../docs/modules/ask-the-handbook/index/summary.md)
- [Memory and knowledge](../../docs/design/memory-and-knowledge.md)
