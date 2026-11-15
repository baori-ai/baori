# GitHub: api

Driver `github` from `@baori/connector-github`. Settings: `clientId` and `clientSecret` through `env()`, and `repositories`, a plain list of `owner/repo` names the build requires.

| Tool               | Access | Input                                                                                                 |
| ------------------ | ------ | ----------------------------------------------------------------------------------------------------- |
| `get-issue`        | read   | `owner`, `repo`, `issue_number` (integer)                                                             |
| `get-pull-request` | read   | `owner`, `repo`, `pull_number` (integer)                                                              |
| `search-issues`    | read   | `type` (`issue` or `pull-request`, required), `state`, `label`, `author`, `words`, `per_page`, `page` |
| `add-comment`      | write  | `owner`, `repo`, `issue_number`, `body`                                                               |
| `create-issue`     | write  | `owner`, `repo`, `title`, `body`, `labels`                                                            |

Webhook: signing `github`, secret `GITHUB_WEBHOOK_SECRET`, delivery id header `X-GitHub-Delivery`. A run started by an event gets `{event, payload}`, `event` from `X-GitHub-Event`. A ping answers `{"dropped":"ping"}` and an unlisted repository `{"dropped":"not listed"}`, both 200.
