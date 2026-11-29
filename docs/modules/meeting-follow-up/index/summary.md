# Meeting follow-up (the example)

**State:** built on fakes. **Package:** `meeting-follow-up` (private), in `examples/meeting-follow-up/agents`, a project of its own beside [Lead follow-up](../../lead-follow-up/index/summary.md).

## What it is for

Meeting notes and the attendees come in; Baori reads the person's Outlook calendar for the first free hour in the week after the meeting, drafts a follow-up email and proposes one event. A person approves each write on its own Microsoft Teams card, the email first and the event only after the email card is decided. It plays on fakes with no tenant, through the Microsoft 365 connector and the Teams fake, and proves scenarios F1 Approve, F2 Refuse and F3 Change of the [real agent test plan](../../../real-agent-test-plan.md).

## What it holds

| Item        | Value                                                                                                                                                                                                                                                    |
| ----------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Scripts     | `dev` (`baori dev`), `build` (`baori build`), `test` (`tsx --test tests/*/*.test.ts`)                                                                                                                                                                    |
| Connections | `outlook` on the Microsoft 365 connector, signed in per person, `teams` for the approval cards (the fake when no tenant is set) and `anthropic`; `baori doctor` lists each with its dot                                                                  |
| Agent       | `meeting-follow-up` in `app/meetings/agents/meeting-follow-up/`: the week's events, the free hour, a draft, a fixed check that every recipient attended, then `sendFollowUp` before `send-message` and `bookMeeting` before `create-event`               |
| Changes     | The email card may change `message.subject` (kind `text`); the event card may change `subject` (`text`), `start.dateTime` (`start`) and `end.dateTime` (`end`). Recipients, body, attendees and time zones never change; the end must be after the start |
| Ways in     | `entries/agents.ts`: http at `/meetings`                                                                                                                                                                                                                 |
| Story       | The README tells it step by step, proved by `tests/meetings/story.test.ts`; `test/meeting-follow-up-play.test.ts` at the root plays F1 to F3 on a guard on fakes                                                                                         |

## Typecheck

Has a `tsconfig.json` in the root project references, so `npm run typecheck` covers it.
