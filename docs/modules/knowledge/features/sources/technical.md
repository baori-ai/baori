# Where documents come from: how it works

- **The source ability.** A connector package with a `source` block names its two read tools, changes and read. `knowledge.Connection` calls them through the guard's live HTTP executor, from the compiled method and path, with the connection's signed-in credentials, inside the package's declared hosts. An agent grant never reaches these tools live.
- **Sign-in.** The guard makes every token exchange and renews a token before it expires: Drive's OAuth refresh, SharePoint's client credentials; Notion uses its static token. A minted or refresh token joins the guard's secrets, so no event, log or report holds it.
- **Calls.** Each call has a timeout and bounded retries with backoff that honour `429` and `Retry-After`. Pages read, documents skipped, retries and waits reach the events as counts only.
- **Readable types** are in the [sync page](../sync/technical.md). An unreadable or over-size document is listed and the sync goes on; a revoked connection stops that source with a sentence naming it in `.baori/connections.json`.
- **To-confirm findings** (the Drive file types read at launch, where SharePoint is tested) are recorded with their source and check date in [decisions during build](../../../../decisions-during-build.md).
- **Packages.** `packages/connector-google-drive`, `packages/connector-notion` and `packages/connector-sharepoint`, each passing the connector suite's source assertions. See [connectors](../../../../instructions/connectors/README.md).
