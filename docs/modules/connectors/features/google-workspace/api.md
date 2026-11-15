# Google Workspace: the API

| Tool              | Access | Scope             | Input                                                                                           | Output                                                       |
| ----------------- | ------ | ----------------- | ----------------------------------------------------------------------------------------------- | ------------------------------------------------------------ |
| `search-messages` | read   | `gmail.readonly`  | `from` (an address), `subject` (one word), `after`, `before` (`YYYY/MM/DD`), `maxResults`       | Message and thread ids, and the next page token              |
| `read-message`    | read   | `gmail.readonly`  | `id`                                                                                            | `headers` (from, to, cc, subject, date), `text`, `truncated` |
| `send-message`    | write  | `gmail.send`      | `to`, optional `cc` (plain addresses), `subject` (one line), `body`                             | The sent message's id and thread                             |
| `list-events`     | read   | `calendar.events` | Optional `timeMin`, `timeMax`, `maxResults`, `pageToken`                                        | The person's events on their primary calendar                |
| `create-event`    | write  | `calendar.events` | `summary`, `start`, `end`, optional `description` and `attendees`; `sendUpdates` is fixed `all` | The event made, or only its id when it was made already      |

| Setting in `config/connections.ts` | What it takes                                                                                                 |
| ---------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| `driver`                           | `google-workspace`                                                                                            |
| `clientId`, `clientSecret`         | `env('GOOGLE_WORKSPACE_CLIENT_ID')`, `env('GOOGLE_WORKSPACE_CLIENT_SECRET')`: the package's own Google client |

Each end user signs in once with `baori connect <connection> --as <person>`; see [sign-in](../../../../instructions/connectors/sign-in.md). There is no webhook.
