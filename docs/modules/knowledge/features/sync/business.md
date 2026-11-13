# Reading documents in

A business keeps its policies, help articles and price lists where it already works. `baori knowledge:sync policies` reads them into the knowledge set an agent searches, and picks up only what is new, changed or deleted since the last sync.

Before anything costs money, the command shows a report: what is new, changed and deleted, which documents have no structure to cut at, which may hold personal data, which types are not read, and what the embeddings would cost. The embeddings are made only after a yes at the terminal or `--yes`. Without the go-ahead the documents are still read in, and the agent finds them by words.

A sync can also run on the clock with the same words as a scheduled agent: `entry.schedule(Policies).daily().at(3)`. A scheduled sync is paid from the month budget of the agent that searches the set. When the budget left cannot hold a document's embeddings, the document is still searchable by words and its passages wait for a later sync; the reason is recorded. A changed embedding model never starts a full re-read on the schedule.
