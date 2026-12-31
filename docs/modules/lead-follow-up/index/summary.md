# Lead follow-up (the example)

**State:** built. **Package:** `lead-follow-up` (private), in `examples/lead-follow-up/agents`, a project of its own beside [Acme Shop](../../acme-shop/index/summary.md).

## What it is for

A new lead, from a form or from a signed HubSpot `contact.creation` event, is looked up in HubSpot, a short follow-up is drafted, and a person approves the mail before it goes and the note before it is saved on the contact. It plays on fakes with no key and no account, through the [HubSpot connector](../../connectors/features/hubspot/business.md) and its fake.

## What it holds

| Item        | Value                                                                                                                                                                                                                                                                        |
| ----------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Scripts     | `dev` (`baori dev`), `build` (`baori build`), `test` (`tsx --test tests/*/*.test.ts`)                                                                                                                                                                                        |
| Connections | `hubspot` with its `account`, `mail` on the [email connector](../../connectors/features/email/business.md) with its username and password keys, played on its fake, and `anthropic`; `baori doctor` lists each with its dot                                                  |
| Agent       | `follow-up` in `app/sales/agents/follow-up/`: a contact lookup, three gates, a draft, then each write behind its own approval, `sendFollowUp` and `saveNote`                                                                                                                 |
| Loop agent  | `lead-list` in `app/sales/agents/lead-list/`: one `.each` line over a list of leads, kept by the lead's id, that says who to answer first                                                                                                                                    |
| Ways in     | `entries/agents.ts`: http at `/leads`, and the webhook `hubspot-leads` signed with `hubspot-v3` and subscribed to `contact.creation` with `.on`, so each new contact in a delivery starts one run and a resent delivery starts none; http at `/lead-list` for the loop agent |
| Story       | The README tells it one step per acceptance, proved by `tests/sales/story.test.ts`; `test/lead-follow-up-play.test.ts` at the root plays it on a guard on fakes                                                                                                              |

## Typecheck

Has a `tsconfig.json` in the root project references, so `npm run typecheck` covers it.
