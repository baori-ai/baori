# Ask the Handbook (the example)

**State:** built on fakes. **Package:** `ask-the-handbook` (private), in `examples/ask-the-handbook/agents`, a project of its own beside [Meeting follow-up](../../meeting-follow-up/index/summary.md).

## What it is for

A staff question comes in at an HTTP front door, with a key. Baori searches a knowledge set fed from one SharePoint library, answers from the passages it finds and names the source document. When no document covers the question, the staff member is told it went to the named team contact, the contact is notified and the run ends as handed over, with no invented answer. There is no approval step. It plays on fakes with no tenant and proves scenarios H1 to H8 of the [real agent test plan](../../../real-agent-test-plan.md).

## Who can read what

Owners pick a library that everyone who can ask may read. Every asker is answered from the whole library. Per-asker access is later work.

## What it holds

| Item        | Value                                                                                                                                                                                                     |
| ----------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Scripts     | `dev` (`baori dev`), `build` (`baori build`), `test` (`tsx --test tests/*/*.test.ts`)                                                                                                                     |
| Connections | `sharepoint` on the SharePoint connector, `slack` for the contact's notice and `anthropic`; `baori doctor` lists each with its dot                                                                        |
| Agent       | `ask-the-handbook` in `app/handbook/agents/ask-the-handbook/`: the handbook is searched, a question nothing covers is handed to the people team, the answer names its document                            |
| Knowledge   | `Handbook`, one SharePoint library; `.md` and `.txt` are read, Word and PDF are counted as not read in the sync report                                                                                    |
| Ways in     | `entries/agents.ts`: http at `/handbook`, keyed, never public                                                                                                                                             |
| Story       | The README tells it step by step, proved by `tests/handbook/story.test.ts`; `test/ask-the-handbook-play.test.ts` and `test/ask-the-handbook-faults.test.ts` at the root play H1 to H8 on a guard on fakes |

## Typecheck

Has a `tsconfig.json` in the root project references, so `npm run typecheck` covers it.
