# @baori/connector-sharepoint

The SharePoint connector for Baori. It feeds a knowledge set from one SharePoint document library through Microsoft Graph. It is data and holds no call code: the `baori` block of its `package.json` declares the hosts, the sign-in and the source; `openapi.json` describes the two operations; `fake.js` answers both on fakes. It never reads a key.

SharePoint is proven on fakes only: its live check is pending until a tenant is named, a qualifying Microsoft 365 developer sandbox or an existing tenant. See the SharePoint entries of [decisions during build](../../docs/decisions-during-build.md).

- The hosts the guard may reach: `login.microsoftonline.com`, to ask for a token, and `graph.microsoft.com`, to list and read. Each connection also names its own site host, such as `contoso.sharepoint.com`, in its `site` setting; it must end with `.sharepoint.com` and joins that connection's hosts.
- Sign-in: client credentials. The guard asks `https://login.microsoftonline.com/{tenant}/oauth2/v2.0/token` for a short-lived token with the `https://graph.microsoft.com/.default` scope, the tenant, client id and secret read from `SHAREPOINT_TENANT`, `SHAREPOINT_CLIENT_ID` and `SHAREPOINT_CLIENT_SECRET`. The package holds the names and never a value.
- Least privilege: grant the app registration the `Sites.Selected` application permission, then give it read on the one site the set reads. Graph's driveItem pages name `Files.Read.All` as least privileged and do not list `Sites.Selected`, so that is confirmed live when a tenant exists. The package's `scopes` stay empty, since a client credentials token carries the permissions granted to the app and not scopes it asks for.

## Tools

| Tool                       | Access | What it does                                                              |
| -------------------------- | ------ | ------------------------------------------------------------------------- |
| `sharepoint/list-changes`  | read   | Lists what changed in the library since the last delta, a page at a time. |
| `sharepoint/download-file` | read   | Downloads one file of the library.                                        |

`sharepoint/list-changes` and `sharepoint/download-file` are source-only tools: they feed a knowledge set, and the guard calls them live only for that set's sync and search. An agent step granted one is not live-callable: `baori doctor` shows it as not live-callable, and a live run refuses the step before any key is read (`TestAgentGrantOfASourceOnlyToolIsNotLiveCallable` in `runtime/internal/connector/live_test.go`).

## How a sync reads SharePoint

The first sync reads the whole library through the drive delta. Each page's `@odata.nextLink` turns the page, and the last page's `@odata.deltaLink` is kept as the resume marker once the sync is applied, so the next sync reads only what changed. An item with the `deleted` facet is withdrawn from the set. When Graph answers `410 Gone` because the kept token is too old, the guard reads the library again from the start, and a document no longer listed is withdrawn. A folder has no content, so it is counted as not read.

A download answers `302` with a preauthenticated address. The guard follows it without the Authorization header, and only to the connection's own hosts, its site host among them; a download address on any other host is refused and named. A `429` or `503` is waited for as its `Retry-After` says, a bounded number of times. `text/plain`, `text/markdown` and `text/csv` files are read; Word, PDF and every other type are counted as not read in the sync report.

## Install

The package is private to this repository for now. A project lists it in its dependencies, and installing at the root links it:

```sh
npm install
```

## Example

Add the connection in `config/connections.ts`, each secret read from the environment and the site host in plain words:

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  sharepoint: {
    driver: 'sharepoint',
    tenant: env('SHAREPOINT_TENANT'),
    clientId: env('SHAREPOINT_CLIENT_ID'),
    clientSecret: env('SHAREPOINT_CLIENT_SECRET'),
    site: 'contoso.sharepoint.com',
  },
})
```

Name the library as a source of a knowledge set, by its drive id:

```ts
import { Knowledge, source } from 'baori'

export class Policies extends Knowledge {
  override readonly key = 'policies'
  override readonly purpose = 'Answers from what the shop wrote down.'
  override readonly from = ['knowledge/policies', source('sharepoint', '<drive id>')]
}
```

Then sync it with `baori knowledge:sync Policies`. On fakes the library comes from `fake.js`, with no tenant and no network.

## Check it

```sh
npm test --workspace packages/connector-sharepoint
```

It runs the Baori connector suite, its source assertions included, on this folder, then checks the sign-in, the hosts, the source and the fake.

## Docs

See [Knowledge sync](../../docs/modules/knowledge/features/sync/api.md), [Connectors](../../docs/instructions/connectors/README.md), and Microsoft's [client credentials](https://learn.microsoft.com/en-us/graph/auth-v2-service), [selected permissions](https://learn.microsoft.com/en-us/graph/permissions-selected-overview), [delta](https://learn.microsoft.com/en-us/graph/api/driveitem-delta), [content](https://learn.microsoft.com/en-us/graph/api/driveitem-get-content) and [throttling](https://learn.microsoft.com/en-us/graph/throttling) pages.
