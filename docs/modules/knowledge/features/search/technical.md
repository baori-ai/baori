# Searching a set: how it works

- **Where it runs.** `runtime/internal/engine/knowledgestep` runs the search line. The driver gives at most 100 candidates (20 by default), filtered by tenant and set; the guard ranks, drops repeats, fills the set's budget (`maxKb`, 2 by default) and marks every passage untrusted.
- **By meaning.** The guard embeds the question through the model driver path (`models.Embedder`), with the set's pinned model, budgeted and metered; the worker never holds a key.
- **Shaping.** With `modelShaping` naming a model list of `config/models.ts`, the guard asks that model to shape the passages; the cost is shown on the bookshelf. Unset, code shapes them.
- **Re-read after a model change.** `PlanReRead`, `ReReadStep` and `CompleteReRead` keep answering from the old copy until a re-read switches the set in one step. That state lives only in the guard's memory, and `baori knowledge:sync` does not plan a re-read yet: a sync after a model change leaves the stored vectors under the old model until each document changes. This is a limit, TD-01M7AQ8TP1SJ5C8BKCFR88X0NY, pinned by `runtime/internal/knowledge/syncs/reread_test.go`.
