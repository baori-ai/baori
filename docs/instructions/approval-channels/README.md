# Approval channels: answering an approval in Slack or Teams

An approval can ask its people in Slack as well as in the console. The card is posted by your guard through your own Slack app; Egret never sends or sees it. A channel is a surface, never an authority: Slack carries the question and the answer, and the guard's approval rules decide, exactly as they do for an answer in the console.

## Naming the channel

An approval names a channel by the connection it goes through. The connection is the same `slack` connection your tools and notifications use, from `@baori/connector-slack`, whose package declares an approval channel:

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  slack: { driver: 'slack', key: env('SLACK_BOT_TOKEN') },
})
```

```yaml
approvals:
  largeRefund:
    approvers: [support-lead]
    slack: '#refund-approvals'
    canChange: [amount]
```

A key that names no connection, such as `phone: true`, stays what it was: a message in the outbox. The console inbox is always included.

## Who may answer

The guard maps a Slack user to an approver through `config/approvers.ts`, which you keep in git and release like every setting:

```ts
import { defineApprovers } from 'baori'

export const approvers = defineApprovers({
  sara: { roles: ['support-lead'], slack: 'U01SUPPORT1' },
  maya: { roles: ['finance'], slack: 'U02FINANCE1' },
})
```

The build compiles it to `.baori/approvers.json`. A person is matched by their Slack member id only, never by a display name or an email, and the build refuses a value that is not a member id, the same id under two people, and a channel key that names no approval channel connection. Copy the member id from the person's Slack profile.

A person may carry `operator: true`. It gives that person's console session operator rights (controls, reload, workers) only inside the sign-in reconfirm window (five minutes by default, `reconfirm` in `config/signin.ts`). The guard alone reads the mark. A stale sign-in is sent to `/console/sign-in/start?fresh=1` and back to the same page.

A person may carry `personalData: true`. It lets that signed-in person show, correct and erase what is kept about a person, and each action asks them to confirm it is them. It works only where step-up is set up. `operator: true` does not include it. In the console it is "Correct a record" on the page What Momo learned.

A Slack answer counts when the identity holds an open slot by its name or one of its roles, is not the person whose key started the run, and has not answered already. The same person answering in Slack and in the console counts once. Everything else the engine already does still holds: N of M distinct people, single-use answers, the deadline, re-approval after a value changes, and the bound digest when the write runs.

## The card

The card says the agent and run, what will change in plain words, who the write addresses, the values a person may change, the risk, who may answer and the deadline in each reader's own time zone. It shows nothing else of the run: customer details stay behind the run page link, since everyone in the channel can read the card. The one exception is who a send, invite or post goes to, since a person never approves a send without seeing it.

Who the write addresses comes first, above every other value and never folded away, in the order From, To, Cc, Bcc, Reply-To and Invitees, whatever the flow's `shows` names. The guard lays these rows once from the package's addressee declaration, and the console, Slack and Teams lay out the rows they are given. A field with no value reads "nobody named" and one the guard cannot read "not known". When the rows would pass 3000 characters as the channel writes them, after escaping (a name such as `Sara <sara@shop.example>` grows in Slack, where `<` and `>` are escaped), the chat card shows how many addresses each row holds and sends the approver to the run page in the console, which lists everyone.

- Low and medium risk: **Approve**, **Refuse** (with Slack's confirm) and, when the approval has `canChange`, **Change**, which opens a form holding exactly those fields.
- High risk: no buttons. The card says the approval must be answered in the console after signing in again, and links to the run page. A high-risk approval is answered in the console only.
- After an answer the buttons go, and the card says who answered, when and through which channel, with proposed and approved values side by side when they differ. An expired card says so, and a card replaced after a value changed points to the new one.

Reminders and escalation post once each in the card's thread, naming the time left.

## A hand-over to a team

A gate written with `.orHandOver(team)` that does not hold stops the run and tells the team. A step with `.orHandOver(team)` that fails does the same, once, also when the run is resumed. The message names the step and never the error. The guard writes one outbox message to the team, on the outbox channel `team` with the team as its address, or on the channels its `via` names when it has one. It also posts a note on each approval channel to every person `approvers.json` gives that role, by their user id on that connection, or by email at their address when your guard sends approval emails. The note names the run, the agent and the gate or step, links to the run page and has nothing to answer. No new kind of channel is involved, and a person with no id on a connection is not told there. Because the run has already stopped, the note is not recorded as `notify.sent` on the run.

## When an answer is refused

A press from someone not in `config/approvers.ts`, outside the slot's roles, the run's own starter, late, or on a replaced card records nothing. The person who pressed gets a polite reply only they can see, at most three a minute, and every attempt is an `approval.answer_refused` event on the run.

## Slack app settings

In your Slack app:

1. Under **OAuth and Permissions**, add the bot scope `chat:write`, install the app and set `SLACK_BOT_TOKEN`.
2. Under **Basic Information**, copy the signing secret into `SLACK_SIGNING_SECRET`.
3. Under **Interactivity and Shortcuts**, turn interactivity on and set the request URL to `https://<your guard>/webhooks/slack/answers`, with `slack` your connection's name.
4. Invite the app to the channel the approval names.

Every press is verified with the signing secret over the raw body before anything reads it, as for a [webhook](../webhooks/README.md). The guard answers Slack at once and records the answer right after.

## On fakes

On fakes the Slack fake records every card, update and thread reply, and `POST /api/channels/<connection>/press` plays a signed press through the same entry, so the whole loop runs with no workspace. It needs the dev key or a key with `operator`, and any other key gets 403. A post that fails is tried again with backoff, honouring Slack's Retry-After, and stops on a revoked token, a removed app or a missing scope. Either way the run waits, and the console stays the place to answer.

Cards are posted away from the run lock, in order for each approval, and a card's `notify.sent` event is recorded once its post finishes, so it can land after other events of the run, though never after `RUN_FINISHED`: a card that changes once its run has ended keeps that state in its own record only. Only a card shown while its approval is still pending lands on the stream (posted, reminded, escalated, reposted, or answered by one of two approvers). A card that shows the approval answered, declined or expired keeps that state in its own record only, since the run resumes at that moment and whether the card's report reached the stream first would depend only on how fast the machine was. Shutting the guard down stops a stalled post.

## Microsoft Teams

Teams is the second channel on the same driver interface, from `@baori/connector-teams`, through your own Azure bot. The card content and the change form come from the same code as Slack's, so they show the same values, risk, approvers and deadline, and the form holds exactly the `canChange` fields. Every answer goes through the same check as Slack and the console. Proven on the Teams fake; the live check waits for a tenant and a bot.

A `canChange` name may be a dotted path into the write's input, such as `message.subject` or `start.dateTime`. The change form fills each field with the proposed nested value and sends the edit back under the same dotted name; only that leaf changes, so recipients, attendees and time zones go out as proposed. An approval's `changeKinds` marks a field `text`, `start` or `end`. A `start` or `end` field takes only a date-time in the same form as the proposed value: no offset when the proposal has none, an offset when it has one; other text or the other form is answered with `Give a time, such as 2026-11-24T10:00:00.` A change that leaves the end at or before the start is answered on the end field with `The end must be after the start.` and the card keeps waiting. A change naming both a field and a field inside it, such as `message` and `message.subject`, is answered with `This field cannot be changed here.`

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  teams: {
    driver: 'teams',
    tenant: env('TEAMS_TENANT_ID'),
    clientId: env('TEAMS_APP_ID'),
    clientSecret: env('TEAMS_APP_PASSWORD'),
  },
})
```

An approval names the channel's conversation id, as `teams: '19:...@thread.tacv2'`, and `config/approvers.ts` maps each person to their Microsoft directory object id, a lowercase GUID, under the connection's name. Set the bot's messaging endpoint to `https://<your guard>/webhooks/teams/answers`.

What differs from Slack, and why:

- **The check.** Each answer carries a Bot Framework token, checked against Microsoft's published keys fetched through the connection's fence: the signature, a key endorsed for Teams, the issuer, the audience equal to `TEAMS_APP_ID`, the time window and the reply address the token names. A token that fails is refused with 401 and nothing else happens.
- **The tenant.** A press from another tenant than `TEAMS_TENANT_ID` is refused and recorded as `other-tenant`, since one bot can serve many tenants.
- **The reply address.** An activity whose reply address is outside the package's hosts is refused with 403, and no call is made.
- **The replies.** Teams waits on each press for its answer, so the guard answers it at once: the change form opens as that answer, and a refusal is shown in it to the person who pressed only. Closing the form sends Teams nothing, so no answer is recorded and the approval stays open until its deadline. Refuse has no confirm step, as Teams' card buttons have none.

## Email

An approval can also ask its people by email, through your own mail connection from `@baori/connector-email`. Your guard sends it, live only, and it needs three things:

1. A mail connection, such as `mail`, and an approval that names it: `mail: true`.
2. Each approver's address under that connection's name in `config/approvers.ts`, as in `sara: { roles: ['support-lead'], mail: 'sara@shop.example' }`. It must be one plain address, and no two people may share one.
3. `BAORI_MAIL_LINK_KEY`, 32 random bytes in base64, such as `openssl rand -base64 32` prints, and `--console` set to the public address of your guard.

Each person who may answer gets one email with a link of their own. The email names the agent and the environment and no business details. Opening the link answers nothing: the page asks Approve or Reject, the first submit records the answer and the run goes on, and a second submit records nothing. A link works for 24 hours, or until the approval's deadline when that is sooner. An address never says who somebody is: only the link does.

A high-risk approval asks for a fresh confirmation on the page, as the person `users` in `config/approvers.ts` names at your one issuer. A person with none, or with several, answers it in the console.

An email that was not sent is a `notify.sent` event with the card state `failed` and one of the reasons `no-address`, `approvers-file` and `not-sent`. The run keeps waiting and the console stays the place to answer. Without the key, or on fakes, `mail: true` stays a message in the outbox.

## Re-confirming a high-risk answer

In live mode a high-risk approval takes an answer only from a named person signed in to the console whose sign-in (`auth_time`) is at most five minutes old, or the issuer's own `reconfirm` window in `config/signin.ts`. An operator key and a typed name alone are refused, as is an older sign-in: the answer is not sent, the approval stays open, and the card asks the person to sign in again. Signing in again goes through `/console/sign-in/start?fresh=1`, which asks the issuer for `prompt=login`, and brings the person back to the same card, still pending, where they choose approve or decline again; nothing chosen before the sign-in is sent. A cancelled or failed sign-in comes back to the card saying the answer was not sent. On fakes the dev key keeps answering, and an operator key keeps answering approvals that are not high risk.

The answer records the verified person (`<issuer>#<subject>`), the sign-in time it was checked against and the channel, and `approval.answered` carries them as `person`, `signedInAt` and `answeredAt`. No token, code, verifier or refresh token is recorded, logged or part of an error. When two answers arrive at once, from two channels or a double click, the first is taken and the second is told the approval is already answered.
