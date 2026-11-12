# Approval channels: answering an approval in Slack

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

A key that names no connection, such as `email: true`, stays what it was: a message in the outbox. The console inbox is always included.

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

A Slack answer counts when the identity holds an open slot by its name or one of its roles, is not the person whose key started the run, and has not answered already. The same person answering in Slack and in the console counts once. Everything else the engine already does still holds: N of M distinct people, single-use answers, the deadline, re-approval after a value changes, and the bound digest when the write runs.

## The card

The card says the agent and run, what will change in plain words, the values a person may change, the risk, who may answer and the deadline in each reader's own time zone. It shows nothing else of the run: customer details stay behind the run page link, since everyone in the channel can read the card.

- Low and medium risk: **Approve**, **Refuse** (with Slack's confirm) and, when the approval has `canChange`, **Change**, which opens a form holding exactly those fields.
- High risk: no buttons, only the run page link. A high-risk approval is answered in the console.
- After an answer the buttons go, and the card says who answered, when and through which channel, with proposed and approved values side by side when they differ. An expired card says so, and a card replaced after a value changed points to the new one.

Reminders and escalation post once each in the card's thread, naming the time left.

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

Cards are posted away from the run lock, in order for each approval, and a card's `notify.sent` event is recorded once its post finishes, so it can land after other events of the run, though never after `RUN_FINISHED`: a card that changes once its run has ended keeps that state in its own record only. Shutting the guard down stops a stalled post.

## Not built yet

The Teams driver is the next one on the same interface. Re-confirming who answers a high-risk approval waits for the sign-in package, and the console's answers stay unverified names until then.
