# Meeting follow-up

After a meeting, Baori reads the organiser's Outlook calendar, drafts a short follow-up email, and proposes one next meeting in the first free hour of the following week. It waits for a person twice in Microsoft Teams: once before the email goes, and once before the meeting is booked. It plays on fakes with no key and no Microsoft tenant.

The app lives in `agents/`. Paths in this file are relative to it, and `npm run` and `npm test` run from `agents/`.

## Install

Node 25 or later, and Go, since dev builds the guard.

```sh
npm install
npm run build
```

`npm run build` at the repository root builds `@baori/contract` and `baori`. In `agents/`, `npm run build` builds the agent into `.baori/plans/` and `npx baori doctor` lists the `outlook`, `teams` and `anthropic` connections, each with its dot.

## The story

1. A meeting is held: a request hands in the notes, the attendees' email addresses and the day it was held.
2. The calendar is read for the week after that day, Monday to Friday. The first free hour from 09:00 to 17:00 is the one proposed, and a week with no free hour ends the run there with its reason, before anything is drafted or asked.
3. A follow-up is drafted: a subject and a few lines that sum up the notes. A draft addressed to anyone who did not attend, or to nobody, stops the run with its reason before any approval is asked, and nothing is sent.
4. A person approves the email in Teams. The card shows the recipients, the subject and the exact text, and the approver may change the subject and nothing else. A refused email ends the run before the meeting is raised.
5. A person approves the meeting in Teams. The card shows the subject, the start, the end and the attendees; the approver may change the subject and the start and end, which must stay in order. An approved email stays sent if the meeting is refused, and the run says who refused it.
6. The run ends with the addresses the email went to and the event made, which invites every attendee.

The email is sent from the organiser's own mailbox and the event is made in their own calendar through `@baori/connector-microsoft-365`, which signs each person in with their own Microsoft account. On fakes, start the run as a person with `baori connect --as`.

## Run it

From `agents/`, `npm run dev` builds the agent, starts the guard and the worker on fakes, and prints how to start a run and how to answer each approval. Try this input:

```json
{
  "notes": "We agreed to ship the pilot in December and to review costs next week.",
  "attendees": ["robin@example.com", "sam@example.com"],
  "heldOn": "2026-11-12"
}
```

The week searched comes from `heldOn`, never from the clock, so a run is the same on any day. The flow is in `app/meetings/agents/meeting-follow-up/MeetingFollowUp.ts`, its permissions in `agent.yaml` beside it, the two approvals in `app/meetings/approvals/` and the free-hour search in `app/meetings/slots/free-slot.ts`. `npm test` runs the example's own tests.

## The scenarios on fakes

`test/meeting-follow-up-*.test.ts` at the repository root plays each scenario of the real agent test plan through `baori dev`, pressing the Teams fake as the approver.

- F1 Approve, F2 Refuse and F3 Change: `meeting-follow-up-play.test.ts`.
- F4 Change outside the rule: a press that changes the recipients is refused on the card, and a later approve sends once to the attendees.
- F5 Wrong approver: a press by a Teams user who is not mapped is answered in its own reply and records nothing.
- F6 Bad draft: a draft for a non-attendee stops the run before any card.
- F7 Overnight: the test clock moves a day after a restart, and one reminder comes.
- F8 Lost answer: a throwing send fake, in a test copy only, parks the run; the play settles it as happened and the run goes on without sending again.
- F9 Withdrawn sign-in: after a withdrawal the next run fails at the first Outlook step until the person signs in again.
- F10 Two runs at once: each card decides only its own run.

## Going live

Set `MICROSOFT_365_CLIENT_ID` and `MICROSOFT_365_CLIENT_SECRET` for the sign-in, and `TEAMS_TENANT_ID`, `TEAMS_APP_ID` and `TEAMS_APP_PASSWORD` for the approval bot, in `.env`. In `config/approvers.ts`, replace the sample directory object id with each approver's own, in lowercase, and in `agent.yaml` name the Teams channel each approval is posted in.

## Docs

- [The Microsoft 365 connector](../../packages/connector-microsoft-365/README.md)
- [The Teams connector](../../packages/connector-teams/README.md)
- [The module summary](../../docs/modules/meeting-follow-up/index/summary.md)
- [Decisions made while building it](../../docs/decisions-during-build.md)
