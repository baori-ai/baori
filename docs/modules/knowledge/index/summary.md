# Knowledge

**State:** built for folders and the fake connection sources; the Drive, Notion and SharePoint packages and the live source executor follow in run 2. **Code:** `runtime/internal/knowledge` (the guard's rules, the sync and its scheduled run), `packages/baori/src/knowledge` (the `Knowledge` class) and `packages/baori/src/cli/knowledge` (`baori knowledge:sync`). The design is [memory and knowledge](../../../design/memory-and-knowledge.md), sections 6 and 10.

## What it is for

A knowledge set is the one name an agent searches: `.search(Policies).for(question)`. Any number of sources feed it, a folder in the app or a connection. The guard holds every rule: it cuts documents into passages at their headings, stamps each with its tenant, data class, source and date, ranks a search by words and, when the set is pinned to an embedding model and the driver declares it, by meaning, fills the set's KB budget and marks every passage untrusted. A driver is a simple store behind the wire contract `knowledge: 1`.

## What exists today

| Feature                                                     | Docs                                                                                                                 |
| ----------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| Reading documents in: the sync, its report and its schedule | [business](../features/sync/business.md), [technical](../features/sync/technical.md), [api](../features/sync/api.md) |

## Where it meets the other modules

- [The guard](../../guard/index/summary.md) runs the search step and the sync, and holds the embedding keys and the month budget.
- [The framework](../../framework/index/summary.md) compiles the `Knowledge` class, `entry.schedule(Policies)` and the `knowledge:sync` command.
- [The living view](../../living-view/index/summary.md) shows a search on the bookshelf, each passage with its source.
