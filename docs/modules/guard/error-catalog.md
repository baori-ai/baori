# The guard's front door: error catalog

Every refusal the front door answers, with its status, sentence, cause and fix. A refusal never says which part failed and never holds the presented key; the log names the key, the route and the time.

| Status | Sentence | Cause | Fix |
| --- | --- | --- | --- |
| 401, `WWW-Authenticate: Bearer` | `This call needs a valid key. Ask the project's owner for one, or make one with baori key:create.` | No key, a wrong, expired or revoked key, the dev key on a live guard, or a key file the guard cannot read | Ask for a key, or make one |
| 403 | `This key may not make this call. Ask for a key that may, or see baori key:create.` | A valid key without `<agent>:run`, `<group>:*` or `operator` for the route; reload or workers without `operator`; a live answer from another machine without `operator` | Ask for a key that may |
| 403 | `This agent has no http or mcp route, so it cannot be started from outside. Add a route for it in entries/ and build again.` | `POST /api/runs` for an agent with no http or mcp route, after the key check | Route it in `entries/` |
| 429, `Retry-After` | `Too many calls with this key. Try again in <n> seconds.` | Over the route's fixed window for this key | Wait the stated time |
| 404 | `there is no tool <name> on this guard` | `tools/call` naming no agent routed `mcp` | Call a listed tool |
| 422 | `<file>: the entries file cannot be routed from: <problem>` | `POST /api/reload` or a swap with a broken `.baori/entries.json`; the previous plans and routes stay | Build again |

At start, a missing or broken `.baori/entries.json` routes nothing and logs one sentence: `nothing is routed, as the entries file cannot be read: run baori build`.
