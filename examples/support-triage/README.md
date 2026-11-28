# Support triage

The support desk of a small shoe shop answers every Zendesk ticket from what the shop wrote down, and puts a customer who writes again at the top of the owner's list. It keeps a notebook about each customer and a bookshelf of the shop's own policies, and the living view shows both. It plays on fakes with no key and no Zendesk account.

The app lives in `agents/` (AF-D165). Paths in this file are relative to it, and `npm run` and `npm test` run from `agents/`.

## Install

Node 25 or later, and Go, since dev builds the guard.

```sh
npm install
npm run build
```

`npm run build` at the repository root builds `@baori/contract` and `baori`. In `agents/`, `npm run build` builds the triage agent into `.baori/plans/` and `npx baori doctor` lists the `shop`, `drive`, `anthropic`, `zendesk`, `zendesk-tickets` and `slack` connections, each with its dot.

## The story

1. A Zendesk ticket arrives: Zendesk posts it to the signed `zendesk` webhook, or a person hands it in at `/support/triage`. A resent delivery starts no second run, and a delivery with a wrong signature is refused.
2. The notebook is read: the desk recalls what it knows about the customer from `CustomerNotes`, and a first-time customer gets the defaults.
3. The bookshelf is searched: `Policies` finds the passages of `knowledge/policies` that match the words of the ticket, by words on fakes with no key and no cost.
4. The order is looked up in the shop's order book, by the id the ticket names.
5. A customer who writes again about the same order is put first: `SecondContact` tells the owner "Second time about the same order", and the reply opens with an apology.
6. A question the bookshelf cannot answer goes to a person, with no invented answer, and the run says it stopped there.
7. The reply is drafted from the passages only, and cites the one it rests on by its address and source.
8. The notebook is written: the topic of the ticket and one more contact, so the next ticket knows.
9. The ticket is triaged: the run ends with the reply and whether the owner was asked to look first.

## Run it

From `agents/`, `npm run dev` builds the agent, starts the guard and the worker on fakes, and prints how to start a run. Play takes the samples in `app/support/agents/triage/samples.json` in order: Sara twice about one parcel, another customer, worn shoes and a delivery question the policies do not answer. Open the living view to watch the notebook and the bookshelf beside the flow.

The flow is in `app/support/agents/triage/Triage.ts` and its permissions in `app/support/agents/triage/agent.yaml`. `npm test` runs the example's own tests; `test/support-triage-play.test.ts` at the repository root plays every step of the story on fakes.

## Going live

Set `ZENDESK_WEBHOOK_SECRET` to the signing secret of the Zendesk webhook, and `ZENDESK_CLIENT_ID` and `ZENDESK_CLIENT_SECRET` for the ticket reads, in `.env`, and set `site` in `config/connections.ts` to your Zendesk address. Start the guard with `--console` set to the public address Zendesk posts to. `ANTHROPIC_API_KEY` lets `baori dev --live` draft the reply with the model.

## Docs

- [The Zendesk connector](../../docs/modules/connectors/features/zendesk/business.md)
- [The module summary](../../docs/modules/support-triage/index/summary.md)
- [Memory and knowledge](../../docs/design/memory-and-knowledge.md)
