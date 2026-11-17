# @baori/connector-teams

The Microsoft Teams connector for Baori. It carries the Teams approval channel: an approval card posted in a Teams channel through the customer's own Azure bot, answered with Approve, Refuse or Change, through the same check as Slack and the console. It is data and holds no call code: the `baori` block of its `package.json` declares the hosts, the env key names, the sign-in, the approval channel and one tool; `openapi.json` describes the tool; `fake.js` answers it on fakes. It never reads a key.

Teams is proven on fakes only: the guard's tests play every press on a Teams fake that signs its answers as the Bot Framework does, under a key made for the test. Its live check is pending until a tenant and a bot are named.

- The hosts the guard may reach: `login.botframework.com`, for the keys that sign the Bot Framework's tokens, `login.microsoftonline.com`, to ask for the bot's token, and `smba.trafficmanager.net`, the Bot Connector service that posts and updates cards.
- The env keys it names: `TEAMS_TENANT_ID`, `TEAMS_APP_ID` and `TEAMS_APP_PASSWORD`. The package holds the names and never a value.
- Sign-in: client credentials. The guard asks `https://login.microsoftonline.com/{tenant}/oauth2/v2.0/token` for a short-lived token with the `https://api.botframework.com/.default` scope, and holds it in memory.
- The scope `channelmessage.send.group` is the resource-specific permission the bot's Teams app asks for to post in a channel, written in lowercase.

## How an answer is checked

Every answer Teams sends the bot carries a Bot Framework token. The guard checks it before it reads the press: RS256 under the key it names, from the set published at `https://login.botframework.com/v1/.well-known/keys`, fetched through the connection's fence and kept a day; a key endorsed for `msteams`; the issuer `https://api.botframework.com`; the audience equal to `TEAMS_APP_ID`; the time window, give or take 5 minutes; and the activity's reply address equal to the one the token names. A press whose reply address is outside the hosts above is refused with no call made.

The person is matched by their Microsoft directory object id (`from.aadObjectId`), the way Slack matches its user id, through `config/approvers.ts`. A press from another tenant than `TEAMS_TENANT_ID` is refused and recorded as `other-tenant`. A refusal is the answer to the press itself, so only the person who pressed sees why.

## Tools

| Tool                    | Access | Scopes                      | What it does                                   |
| ----------------------- | ------ | --------------------------- | ---------------------------------------------- |
| `teams/reply-in-thread` | write  | `channelmessage.send.group` | Posts a message in a channel thread by its id. |

The Bot Connector accepts no idempotency key for a posted message, and the tool says so.

## Install

The package is private to this repository for now. A project lists it in its dependencies, and installing at the root links it:

```sh
npm install
```

## Example

Add the connection in `config/connections.ts`, each secret read from the environment:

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

Map each approver to their directory object id in `config/approvers.ts`, and name the channel's conversation id on the approval, as `teams: '19:...@thread.tacv2'`. The bot's messaging endpoint is the guard's `/webhooks/teams/answers`.

## Docs

How the channel works, and the vendor facts it rests on: [the Teams technical page](../../docs/modules/connectors/features/teams/technical.md) and [approval channels](../../docs/instructions/approval-channels/README.md).

## Registering the webhook

The guard does not register this webhook. In the Azure Bot resource, Configuration, set the Messaging endpoint to this URL. `baori doctor --console <the guard's public address>` and `baori connect <connection> --console <address>` print the exact address and events to paste. The vendor finding, read on 2026-11-17 on the vendor's own page, is recorded in the repository's `docs/modules/connectors/features/webhook-registration/technical.md`.
