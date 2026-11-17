# Linear

A team that tracks its work in Linear can let an agent read an issue, list or search issues, list the teams, create an issue, move an issue to another status and comment on an issue. Every write waits for a person to approve the exact change shown to them.

- **Signing in.** The connection holds a Linear API key with only the Read, Create issues and Create comments permissions, read from `LINEAR_API_KEY`. The guard sends it to Linear's MCP server and nowhere else.
- **Reading.** `get-issue` reads one issue, `list-issues` lists or searches issues and `list-teams` lists the teams. Every answer is the team's or Linear's own text and is untrusted: it never adds a tool or starts a write.
- **Writing.** `create-issue` creates an issue in a team, `update-issue` moves an issue to another status and nothing else, and `create-comment` adds a comment. Nothing is deleted.
- **Events.** Linear can tell Baori about a created, changed or removed issue or comment through a webhook signed with its signing secret. A retried delivery starts no second run.
- **Personal data.** Titles, descriptions, comments, search queries, assignees and every answer are personal data, so the usual redaction and retention apply.
- **Play.** The authored answers answer every tool, so an agent plays with no key and no Linear workspace.

Not in this package: projects, cycles, documents, labels, users, editing any issue field but its status, deleting or archiving, and the GraphQL API directly.
