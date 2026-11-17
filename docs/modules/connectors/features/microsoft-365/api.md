# Microsoft 365: the API

| Tool              | Access | Scope                 | Input                                                                                                                                       | Output                                                                   |
| ----------------- | ------ | --------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------ |
| `search-messages` | read   | `Mail.Read`           | Optional `from` (an address), `subject` (one word), `after`, `before` (`YYYY-MM-DD`)                                                        | Up to ten Inbox messages: id, subject, sender, received time and preview |
| `read-message`    | read   | `Mail.Read`           | `id`                                                                                                                                        | Sender, recipients, subject, received time and body, HTML or text        |
| `send-message`    | write  | `Mail.Send`           | `message`: `subject` (one line), `body.content` (plain text), `toRecipients`, optional `ccRecipients`, each `{ emailAddress: { address } }` | Nothing: Outlook answers 202                                             |
| `list-events`     | read   | `Calendars.Read`      | `startDateTime`, `endDateTime`                                                                                                              | Up to ten events of the default calendar in that window                  |
| `create-event`    | write  | `Calendars.ReadWrite` | `subject`, `start`, `end` (`dateTime` with no offset and `timeZone`), optional `body` and `attendees`                                       | The event made                                                           |

| Setting in `config/connections.ts` | What it takes                                                                                                        |
| ---------------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| `driver`                           | `microsoft-365`                                                                                                      |
| `clientId`, `clientSecret`         | `env('MICROSOFT_365_CLIENT_ID')`, `env('MICROSOFT_365_CLIENT_SECRET')`: the package's own Microsoft app registration |

Each end user signs in once with `baori connect <connection> --as <person>`; see [sign-in](../../../../instructions/connectors/sign-in.md). There is no webhook.
