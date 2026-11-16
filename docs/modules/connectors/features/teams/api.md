# Microsoft Teams: api

Driver `teams` from `@baori/connector-teams`. Settings: `tenant`, `clientId` and `clientSecret` through `env()`, read from `TEAMS_TENANT_ID`, `TEAMS_APP_ID` and `TEAMS_APP_PASSWORD`. Sign-in: client credentials with the `https://api.botframework.com/.default` scope.

| Tool              | Access | Input                                   |
| ----------------- | ------ | --------------------------------------- |
| `reply-in-thread` | write  | `conversationId` (path), `type`, `text` |

Approval channel: `teams`, named on an approval as `teams: '<channel conversation id>'`. Answers arrive at `POST /webhooks/<connection>/answers`, checked with the `teams` scheme (Bot Framework token, audience `TEAMS_APP_ID`). A refused answer is an `approval.answer_refused` event; `other-tenant` is the reason for a press from another tenant.
