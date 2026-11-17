# Searching a set: how it works

- **Where it runs.** `runtime/internal/engine/knowledgestep` runs the search line. The driver gives at most 100 candidates (20 by default), filtered by tenant and set; the guard ranks, drops repeats, fills the set's budget (`maxKb`, 2 by default) and marks every passage untrusted.
- **By meaning.** The guard embeds the question through the model driver path (`models.Embedder`), with the set's pinned model, budgeted and metered; the worker never holds a key.
- **Shaping.** With `modelShaping` naming a model list of `config/models.ts`, the guard asks that model to shape the passages; the cost is shown on the bookshelf. Unset, code shapes them.
- **Re-read after a model change.** While the store keeps a planned re-read of a set (`ReReadOf`), a search of the set runs under the model its stored vectors were made with, so the old vectors answer until the re-read switches the set. A search under a model the plan is not to is refused as before. The plan is kept in the store, so a guard restart does not forget it; see [reading documents in](../sync/technical.md).
