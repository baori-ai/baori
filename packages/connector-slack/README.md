# @baori/connector-slack

The Slack connector for Baori. It is data and holds no call code: the `baori` block of its `package.json` declares the host, the env key name, the scopes and each tool; `openapi.json` describes the operations; `fake.js` answers every tool on fakes. It never reads a key.

For now its tools play on fakes only. Real calls to Slack come in the next change, made by the guard.

- The one host it may reach: `slack.com`.
- The env key it names: `SLACK_BOT_TOKEN`. The package holds the name and never a value.
- Each tool lists the token scopes it needs, and `scopes` in the block is their union.
- Every field of every tool has a data class in the `fields` of its tool.

## Tools

| Tool                     | Access | Scopes                           | What it does                              |
| ------------------------ | ------ | -------------------------------- | ----------------------------------------- |
| `slack/post-message`     | write  | `chat:write`                     | Posts a message in a channel.             |
| `slack/reply-to-message` | write  | `chat:write`                     | Posts a reply in the thread of a message. |
| `slack/lookup-user`      | read   | `users:read`, `users:read.email` | Finds one person by their email address.  |
| `slack/lookup-channel`   | read   | `channels:read`                  | Reads one channel by its id.              |

The names above are for a connection called `slack`. A tool is always granted as `<connection>/<tool>`.

Both writes use Slack's one posting method, so both take `channel`, `text` and `thread_ts`. A reply needs `thread_ts`, the `ts` of the message it answers: `reply-to-message` declares it in `required`, so its input schema refuses a reply without one. Slack accepts no idempotency key for a posted message, and each write says so.

## When Slack says no

Slack reports a failure inside a successful answer: `ok` is false and `error` holds one word, such as `channel_not_found`. Each tool declares that, so such an answer is a stated failure of the step and never a sent message. The fake answers the same way for the channel `C0UNKNOWN`, for an email that starts with `nobody@`, and for a reply with no `thread_ts`.

## Install

The package is private to this repository for now. A project lists it in its dependencies, and installing at the root links it:

```sh
npm install
```

## Example

Add the connection in `config/connections.ts`, with the key read from the environment:

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  slack: { driver: 'slack', key: env('SLACK_BOT_TOKEN') },
})
```

Grant the connection and the tool in the agent's `agent.yaml`:

```yaml
connections: [slack:read]

tools:
  slack/lookup-channel: read
```

Then call it from the agent's flow:

```ts
override flow(): AgentFlow {
  return this.step(tool('slack/lookup-channel'))
}
```

On fakes the answer comes from `fake.js`, with no key and no network.

## Webhooks

Slack signs each event it sends. This package declares the slack signing scheme, the env key `SLACK_SIGNING_SECRET` and the delivery id field `event_id`, so a project can route events in with no check code:

```ts
entry.webhook('slack', Agent).signedWith('slack')
```

The guard checks the X-Slack-Signature and X-Slack-Request-Timestamp headers over the raw body and a five minute timestamp window before anything runs, and a retry with the same `event_id` answers the run it first started. Set `SLACK_SIGNING_SECRET` in `.env` or the environment; `baori doctor` shows the connection grey until it is set. See [Webhooks](../../docs/instructions/webhooks/README.md).

## Approvals

The package declares an approval channel: `"approvals": { "channel": "slack", "scopes": ["chat:write"] }`. An approval in `agent.yaml` that names the connection, such as `slack: '#refund-approvals'`, posts an approval card there through the customer's own Slack app, and an approver answers with its buttons. The guard composes the card, verifies every answer with the same signing secret, and maps the Slack user id to an approver through `config/approvers.ts`. Slack carries the question and the answer only; the approval rules stay in the guard. See [Approval channels](../../docs/instructions/approval-channels/README.md).

## Check it

```sh
npm test --workspace packages/connector-slack
```

It runs the Baori connector suite on this folder, then checks the tool set and the fake.

## Docs

See [Connectors](../../docs/instructions/connectors/README.md) and [Writing a connector](../../docs/instructions/connectors/authoring.md).

## Registering the webhook

The guard does not register this webhook. In the Slack app settings, turn on Event Subscriptions and set this Request URL. `baori doctor --console <the guard's public address>` and `baori connect <connection> --console <address>` print the exact address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
