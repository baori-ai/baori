# Microsoft Teams approval channel: how it works

- **The way in.** Teams answers reach the guard through the customer's own Azure bot, at `POST /webhooks/<connection>/answers`, the same entry as Slack. A press of Approve or Refuse is an Adaptive Card `Action.Execute` invoke activity (`adaptiveCard/action`); Change is an `Action.Submit` that opens the change form as a dialog (`task/fetch` to open it, `task/submit` to send it). The driver is `runtime/internal/channels/teams` on the seam in `runtime/internal/channels/driver.go`.
- **The check before anything reads the press.** Every request carries a Bot Framework bearer token. The guard checks it with the `teams` scheme in `runtime/internal/signing/teams.go`: RS256 under the published key the token names, a key endorsed for `msteams`, the issuer `https://api.botframework.com`, the audience equal to the bot's app id from the connection, and the time window give or take 5 minutes. The activity's `serviceUrl` must equal the token's `serviceurl` claim. Microsoft's keys come from `https://login.botframework.com/v1/.well-known/keys` through the connection's fence, kept a day, and fetched again at most once a minute for an unknown key id. A token that fails any part is refused with 401 and the one delivery sentence, and nothing reaches the single check path.
- **Who pressed.** The person is matched by their Microsoft directory object id (`from.aadObjectId`), the way Slack matches its user id, through the approvers file. The activity's tenant (`conversation.tenantId`) must equal the connection's `TEAMS_TENANT_ID`, or the press is refused and recorded as `other-tenant`.
- **Where replies go.** Every reply to a press is the invoke's own answer, so no call is made for it. An activity whose `serviceUrl` host is not one of the package's hosts, checked through the connection's fence, is refused with 403 before it is read. Cards are posted and updated at `https://smba.trafficmanager.net/teams/` with a client-credentials token held in memory; a failure is a reason code only.
- **What a person sees.** The card shows what will change, the values, the risk, who may answer and by when, then its buttons, its answer or why it closed, and the run page link, from the same card the runtime composes for Slack. A refusal is the invoke's own answer, so only the person who pressed sees why. The change form holds exactly the `canChange` fields; a submitted extra or renamed field is refused in the guard, and closing the form records nothing.

## Vendor facts

Taken from Microsoft's Bot Framework and Teams developer documentation and not yet checked against the live pages; each is package data, so a change on Microsoft's side is a data change.

| Fact                                                                                                                       | Source                                                                                                                                                                 |
| -------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Bot Framework tokens: issuer, audience is the bot's app id, keys from the OpenID metadata                                  | [Authenticate requests from the Bot Connector service](https://learn.microsoft.com/azure/bot-service/rest-api/bot-framework-rest-connector-authentication)             |
| The key set address `https://login.botframework.com/v1/.well-known/keys` and key endorsements                              | [Bot Connector authentication](https://learn.microsoft.com/azure/bot-service/rest-api/bot-framework-rest-connector-authentication)                                     |
| `Action.Execute` sends an `adaptiveCard/action` invoke, answered with the card or a message                                | [Universal actions for Adaptive Cards](https://learn.microsoft.com/microsoftteams/platform/task-modules-and-cards/cards/universal-actions-for-adaptive-cards/overview) |
| Dialogs open on `task/fetch` and send on `task/submit`                                                                     | [Dialogs](https://learn.microsoft.com/microsoftteams/platform/task-modules-and-cards/what-are-task-modules)                                                            |
| A user's directory id is `from.aadObjectId`, the tenant `conversation.tenantId`                                            | [Bot activity schema](https://learn.microsoft.com/azure/bot-service/rest-api/bot-framework-rest-connector-api-reference)                                               |
| A dialog closed without submitting sends the bot nothing                                                                   | [Dialogs](https://learn.microsoft.com/microsoftteams/platform/task-modules-and-cards/what-are-task-modules)                                                            |
| The bot's token: client credentials at `login.microsoftonline.com/{tenant}`, scope `https://api.botframework.com/.default` | [Bot Connector authentication](https://learn.microsoft.com/azure/bot-service/rest-api/bot-framework-rest-connector-authentication)                                     |

## Tests

`test/teams-channel-acceptance.test.ts` names the Go tests behind AC-36 to AC-44 and AC-61: the Teams fake passes `channeltest` unchanged, and the server tests play every press through the answers entry on the fake, beside Slack's.

## Webhook registration

Read on 17 November 2026 on [https://learn.microsoft.com/en-us/azure/bot-service/bot-service-manage-settings](https://learn.microsoft.com/en-us/azure/bot-service/bot-service-manage-settings). The page says the messaging endpoint is viewed and modified in the Azure Bot resource's Configuration pane.

The guard does not register it; `baori doctor --console <address>` and `baori connect` print the exact address and events to paste. In the Azure Bot resource, Configuration, set the Messaging endpoint to this URL.
