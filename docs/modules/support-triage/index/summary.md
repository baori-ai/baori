# Support triage (the example)

**State:** built. **Package:** `support-triage` (private), in `examples/support-triage/agents`, a project of its own beside [Acme Shop](../../acme-shop/index/summary.md) and [Lead follow-up](../../lead-follow-up/index/summary.md).

## What it is for

The support desk of a small shoe shop answers each Zendesk ticket from what the shop wrote down, and puts a customer who writes again first. A signed Zendesk webhook, or a call on http, hands in a ticket; the desk reads its notebook about the customer, searches its bookshelf of policies, looks up the order, and drafts a reply that cites the passage it rests on. A question the policies do not answer goes to a person with no invented answer. It plays on fakes with no key and no Zendesk account. It moved out of Acme Shop on 17 November 2026, which keeps the refund story.

## What it holds

| Item        | Value                                                                                                                                                                                                                        |
| ----------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Scripts     | `dev` (`baori dev`), `build` (`baori build`), `test` (`tsx --test tests/*/*.test.ts`)                                                                                                                                        |
| Connections | `shop` and `drive` on fakes, `anthropic`, `zendesk` (the webhook secret), `zendesk-tickets` on the [Zendesk connector](../../connectors/features/zendesk/business.md) with its client keys, and `slack`; all values from env |
| Agent       | `triage` in `app/support/agents/triage/`: recall `CustomerNotes`, search `Policies`, look up the order, notify `SecondContact` for a returning customer, hand over when nothing is found, draft the reply, remember          |
| Notebook    | `CustomerNotes` in `app/support/memory/`, kept 365 days per customer; the living view shows each recall and remember in the notebook                                                                                         |
| Bookshelf   | `Policies` in `app/support/knowledge/`, read from `knowledge/policies/` and a Drive folder; the living view shows each search and the passages it used on the bookshelf                                                      |
| Ways in     | `entries/agents.ts`: http at `/support/triage` in the `support` group, and the webhook `zendesk` signed with `zendesk`                                                                                                       |
| Story       | The README tells it in numbered steps from the Zendesk ticket to the triaged result, proved by `tests/support/story.test.ts`; `test/support-triage-play.test.ts` at the root plays each step on a guard on fakes             |

## Typecheck

Has a `tsconfig.json` in the root project references, so `npm run typecheck` covers it.
