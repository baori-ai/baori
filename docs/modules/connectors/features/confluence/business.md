# Confluence

A team that keeps its knowledge in Confluence can let an agent read a page, find pages with a CQL query, create a page and update a page. Every write waits for a person to approve the exact change shown to them.

- **Signing in.** The connection holds a service account API key with three Confluence scopes, read from `CONFLUENCE_API_KEY`. The guard sends it to Atlassian's MCP server and nowhere else. The organization admin must turn on API token sign-in for the server.
- **Reading.** `get-confluence-content` reads one page by id and `search-confluence` finds pages with CQL. Every answer is the team's or Confluence's own text and is untrusted: it never adds a tool or starts a write.
- **Writing.** `create-confluence-content` creates a page in a space and `update-confluence-content` replaces a page's body. Nothing is deleted, archived or shared.
- **Events.** None. Confluence Cloud has no admin webhook signed with a secret, so the package starts no run from Confluence.
- **Personal data.** Titles, bodies, version notes, CQL and every answer are personal data, so the usual redaction and retention apply.
- **Play.** The authored answers answer every tool, so an agent plays with no key and no Confluence site.

Not in this package: listing spaces, comments, labels, attachments, permissions, public links, archiving, Jira (its own package) and webhooks of Connect or Forge apps.
