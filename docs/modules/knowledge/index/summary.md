# Knowledge

**State:** built: folders, Google Drive, Notion and SharePoint sources (SharePoint proven on fakes only), search by words on both stores and by meaning on Postgres with pgvector. A changed embedding model is a planned re-read: `baori knowledge:sync` reads the set again under the new model, shows its cost with the same go-ahead and switches the set in one transaction. **Code:** `runtime/internal/knowledge` (the guard's rules, the sync and its scheduled run), `packages/baori/src/knowledge` (the `Knowledge` class) and `packages/baori/src/cli/knowledge` (`baori knowledge:sync`). The design is [memory and knowledge](../../../design/memory-and-knowledge.md), sections 6 and 10.

## What it is for

A knowledge set is the one name an agent searches: `.search(Policies).for(question)`. Any number of sources feed it, a folder in the app or a connection. The guard holds every rule: it cuts documents into passages at their headings, stamps each with its tenant, data class, source and date, ranks a search by words and, when the set is pinned to an embedding model and the driver declares it, by meaning, fills the set's KB budget and marks every passage untrusted. A driver is a simple store behind the wire contract `knowledge: 1`.

## What exists today

| Feature                                                     | Docs                                                                                                                          |
| ----------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------- |
| Reading documents in: the sync, its report and its schedule | [business](../features/sync/business.md), [technical](../features/sync/technical.md), [api](../features/sync/api.md)          |
| Where knowledge and memory are kept: the Postgres drivers   | [business](../features/drivers/business.md), [technical](../features/drivers/technical.md), [api](../features/drivers/api.md) |
| Where documents come from: the sources                      | [business](../features/sources/business.md), [technical](../features/sources/technical.md), [api](../features/sources/api.md) |
| Searching a set: words, meaning and shaping                 | [business](../features/search/business.md), [technical](../features/search/technical.md), [api](../features/search/api.md)    |

## Where it meets the other modules

- [The guard](../../guard/index/summary.md) runs the search step and the sync, one guard at a time under a sync lease of 30 seconds that the guard renews every 10 seconds (losing it cancels the sync), and holds the embedding keys and the month budget.
- [The framework](../../framework/index/summary.md) compiles the `Knowledge` class, `entry.schedule(Policies)` and the `knowledge:sync` command.
- [The living view](../../living-view/index/summary.md) shows a search on the bookshelf, each passage with its source.

## Phase C changes

Each `knowledge:sync` is recorded as a run with its own budget line, and the report prints its run id. The sync reads a source page by page, one item per document, checkpoints its documents and resumes from its bookmark after a restart; a run another part of the guard owns is handed to it when found running. A set can be asked at its sources from the knowledge step, reading only what matched (declared on the Drive and Notion packages).
