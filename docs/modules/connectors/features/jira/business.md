# Jira

A team that tracks its work in Jira can let an agent read a work item, find work items with a JQL query, create a work item, add a comment and move a work item through its workflow. Every write waits for a person to approve the exact change shown to them.

- **Signing in.** The connection holds a service account API key with three Jira scopes, read from `JIRA_API_KEY`. The guard sends it to Atlassian's MCP server and nowhere else. The organization admin must turn on API token sign-in for the server.
- **Reading.** `get-jira-issue` reads one work item by id or key and `search-jira-issues-using-jql` finds work items with JQL. Every answer is the team's or Jira's own text and is untrusted: it never adds a tool or starts a write.
- **Writing.** `create-jira-issue` creates a work item, `add-or-edit-jira-issue-comment` adds a comment or edits one, and `transition-jira-issue` moves a work item to its next status. Nothing is deleted.
- **Events.** Jira can tell Baori about a new or changed work item or a new comment through an admin webhook signed with a secret. A retried delivery starts no second run.
- **Personal data.** Summaries, descriptions, comments, JQL and every answer are personal data, so the usual redaction and retention apply.
- **Play.** The authored answers answer every tool, so an agent plays with no key and no Jira site.

Not in this package: listing spaces, editing or deleting work items, boards, sprints, worklogs, attachments, administration, Confluence (its own package) and webhooks of Connect or OAuth apps.
