# @baori/connector-notion

The Notion connector for Baori. It feeds a knowledge set from the pages of one Notion database. It is data and holds no call code: the `baori` block of its `package.json` declares the host, the sign-in, the Notion version header and the source; `openapi.json` describes the two operations; `fake.js` answers both on fakes. It never reads a key.

- The one host it may reach: `api.notion.com`.
- Sign-in: the internal integration token, read from `NOTION_TOKEN` and sent as a bearer token. The package holds the name and never a value.
- Every call carries `Notion-Version: 2022-06-28`, the version the schemas were written against.
- Notion has no token scopes. The integration reads only the pages and databases shared with it, so share the one database the set reads, with the read content capability only.

## Tools

| Tool                    | Access      | What it does                                        |
| ----------------------- | ----------- | --------------------------------------------------- |
| `notion/query-database` | read, query | Lists the pages of a database, a hundred at a time. |
| `notion/read-blocks`    | read        | Reads the blocks of one page, its text.             |
| `notion/search-pages`   | read, query | Finds the shared pages whose title matches.         |

`query-database` is a `POST`, as Notion's database query is, marked `query: true` because it only queries. `search-pages` is Notion's search, which matches page titles only, so a set asked at the source (`search = 'source'`) finds a page by its title. `notion/query-database`, `notion/read-blocks` and `notion/search-pages` are source-only tools: they feed a knowledge set, and the guard calls them live only for that set's sync and search. An agent step granted one is not live-callable: `baori doctor` shows it as not live-callable, and a live run refuses the step before any key is read (`TestAgentGrantOfASourceOnlyToolIsNotLiveCallable` in `runtime/internal/connector/live_test.go`).

## How a sync reads Notion

Each sync lists the whole database (`full: true`): the cursor only turns pages. A page that is archived, or no longer listed, is withdrawn from the set. Each listed page is read by its blocks: headings open passages, and paragraphs, list items, to-dos, quotes, callouts and toggles are read as their text. Images, embeds, tables and other kinds are counted, and a page with no text block is listed as not read in the sync report. A page is read whole: its block list is paged by `next_cursor`, and the children of a block with `has_children`, such as a toggle or a column, are read after it, while a block that holds another page or database is left to that page. The package bounds one page at 50 block-list calls and three levels of blocks (`source.read.pages`); a rate-limited answer waits its `Retry-After` and counts toward the 50, and the calls keep to about three a second. A page cut at either bound keeps what was read and is named in the sync report's not-read list with the bound it reached; the sync goes on.

## Install

The package is private to this repository for now. A project lists it in its dependencies, and installing at the root links it:

```sh
npm install
```

## Example

Add the connection in `config/connections.ts`, with the token read from the environment:

```ts
import { defineConnections, env } from 'baori'

export const connections = defineConnections({
  notion: { driver: 'notion', key: env('NOTION_TOKEN') },
})
```

Name the database as a source of a knowledge set, by its id:

```ts
import { Knowledge, source } from 'baori'

export class Policies extends Knowledge {
  override readonly key = 'policies'
  override readonly purpose = 'Answers from what the shop wrote down.'
  override readonly from = ['knowledge/policies', source('notion', '<database id>')]
}
```

Then sync it with `baori knowledge:sync Policies`. On fakes the pages come from `fake.js`, with no token and no network.

## Check it

```sh
npm test --workspace packages/connector-notion
```

It runs the Baori connector suite, its source assertions included, on this folder, then checks the sign-in, the source and the fake.

## Docs

See [Knowledge sync](../../docs/modules/knowledge/features/sync/api.md), [Connectors](../../docs/instructions/connectors/README.md) and Notion's [database query](https://developers.notion.com/reference/post-database-query) and [block children](https://developers.notion.com/reference/get-block-children) pages.
