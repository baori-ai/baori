# Connectors

**State:** built: eleven first-party connector packages, each data only (a `baori` block, an API description and a fake), each passing the connector suite. **Code:** `packages/connector-stripe`, `packages/connector-slack`, `packages/connector-google-drive`, `packages/connector-notion`, `packages/connector-sharepoint`, `packages/connector-zendesk`, `packages/connector-hubspot`, `packages/connector-google-workspace`, `packages/connector-github` and `packages/connector-email`, `packages/connector-postgres`. How connector tools are named, granted, played and called live is on the [connectors instructions](../../../instructions/connectors/README.md); this module holds the packages themselves.

## What it is for

A connector package lets an agent use an outside tool without writing call code: the package declares its hosts, its env key names, its sign-in, its scopes and each tool with read or write and a data class per field. The framework compiles it into the connection, the guard calls it live inside the declared hosts, and the package's fake answers every tool in Play with no key and no account.

## The packages

| Package                             | What it gives                                                                                                                         | Docs                                                                                                                                                     |
| ----------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `@baori/connector-stripe`           | Customer, charge and payment reads, and the refund write                                                                              | [README](../../../../packages/connector-stripe/README.md), [authoring](../../../instructions/connectors/authoring.md)                                    |
| `@baori/connector-slack`            | User and channel lookups, posting and replying, and the Slack approval channel                                                        | [README](../../../../packages/connector-slack/README.md), [approval channels](../../../instructions/approval-channels/README.md)                         |
| `@baori/connector-google-drive`     | A knowledge source of the files a person picks                                                                                        | [README](../../../../packages/connector-google-drive/README.md), [sources](../../knowledge/features/sources/technical.md)                                |
| `@baori/connector-notion`           | A knowledge source of one Notion database                                                                                             | [README](../../../../packages/connector-notion/README.md), [sources](../../knowledge/features/sources/technical.md)                                      |
| `@baori/connector-sharepoint`       | A knowledge source of one document library                                                                                            | [README](../../../../packages/connector-sharepoint/README.md), [sources](../../knowledge/features/sources/technical.md)                                  |
| `@baori/connector-zendesk`          | Ticket reads, a typed ticket search, an internal note or public reply, and a status change, on a person's own sign-in                 | [business](../features/zendesk/business.md), [technical](../features/zendesk/technical.md), [api](../features/zendesk/api.md)                            |
| `@baori/connector-hubspot`          | Contact, deal and note reads, contact and deal updates, and a note saved on a contact or deal, on a person's own sign-in              | [business](../features/hubspot/business.md), [technical](../features/hubspot/technical.md), [api](../features/hubspot/api.md)                            |
| `@baori/connector-google-workspace` | Gmail search, read and send, and Calendar list and create, each on the end user's own sign-in                                         | [business](../features/google-workspace/business.md), [technical](../features/google-workspace/technical.md), [api](../features/google-workspace/api.md) |
| `@baori/connector-github`           | Issue and pull request reads, a composed search, a comment and a new issue, in the listed repositories                                | [business](../features/github/business.md), [technical](../features/github/technical.md), [api](../features/github/api.md)                               |
| `@baori/connector-email`            | Send one plain text message over SMTP and search and read the inbox over IMAP, TLS only, from a fixed sender                          | [business](../features/email/business.md), [technical](../features/email/technical.md), [api](../features/email/api.md)                                  |
| `@baori/connector-postgres`         | Run the statements a postgres connection declares, reads READ ONLY and rolled back, writes approved, within row, size and time limits | [business](../features/postgres/business.md), [technical](../features/postgres/technical.md), [api](../features/postgres/api.md)                         |

## Where it meets the other modules

- [The framework](../../framework/index/summary.md) compiles each package's block into `.baori/connections.json` and `.baori/tools.json`, and answers its tools from the package fake in Play.
- [The guard](../../guard/index/summary.md) calls the tools live through its fence, keeps the sign-ins and verifies webhook signatures.
- [Knowledge](../../knowledge/index/summary.md) reads documents in through the three source packages.
- [Acme Shop](../../acme-shop/index/summary.md) uses Slack for approvals and grants its triage agent read on Zendesk tickets.
- [Lead follow-up](../../lead-follow-up/index/summary.md) looks leads up in HubSpot and saves a note on the contact after its approval.
