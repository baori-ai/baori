# The guard's front door: error catalog

Every refusal the front door answers, with its status, sentence, cause and fix. A refusal never says which part failed and never holds the presented key; the log names the key, the route and the time.

| Status | Sentence | Cause | Fix |
| --- | --- | --- | --- |
| 401, `WWW-Authenticate: Bearer` | `This call needs a valid key. Ask the project's owner for one, or make one with baori key:create.` | No key, a wrong, expired or revoked key, the dev key on a live guard, or a key file the guard cannot read | Ask for a key, or make one |
| 403 | `This key may not make this call. Ask for a key that may, or see baori key:create.` | A valid key without `<agent>:run`, `<group>:*` or `operator` for the route; reload or workers without `operator`; a live answer from another machine without `operator` | Ask for a key that may |
| 403 or 401 | The 403 or 401 sentence above | `tools/call` naming no agent routed `mcp` answers as a tool the caller may not call, so a call cannot learn which tools exist | Call a listed tool |
| 403 | `This agent has no http or mcp route, so it cannot be started from outside. Add a route for it in entries/ and build again.` | `POST /api/runs` for an agent with no http or mcp route, after the key check | Route it in `entries/` |
| 429, `Retry-After` | `Too many calls with this key. Try again in <n> seconds.` | Over the route's fixed window for this key | Wait the stated time |
| 422 | `reading the routes: the entries file cannot be routed from: this guard runs with --allow-remote, so it refuses an open route; remove .public() and build again` | A reload or a swap that brings in an open route on a guard started with `--allow-remote`; the previous plans and routes stay | Remove `.public()` |
| 422 | `reading the routes: <file>: the entries file cannot be routed from: <problem>` | `POST /api/reload` or a swap with a broken `.baori/entries.json`; the previous plans and routes stay | Build again |

`guard serve --allow-remote` refuses to start while `.baori/entries.json` holds an open route: `guard serve: --allow-remote is refused while entries.json holds an open route, since a proxy on this machine makes outside callers look local; remove .public() and build again`. A 409 for an approval already answered reaches only a key that may see its run; any other key gets the 403 above. The `Bearer` scheme is read in any letter case.

At start, a missing or broken `.baori/entries.json` routes nothing and logs one sentence: `nothing is routed, as the entries file cannot be read: run baori build`.

## Connection refusals at execute

A tool step that names a connection runs only when its own plan grants that connection at the step's access. Read and write are separate grants, so `payments:write` does not cover a read on `payments`. A sub-agent runs on its own grants, never its parent's. The refusal comes before any call to the worker, so no tool runs; the step fails with the sentence below, which the `STEP_FINISHED` event carries, and the run fails through the usual path.

| Sentence | Cause | Fix |
| --- | --- | --- |
| `the connection is not granted: <agent> runs tool <tool> on connection <name>, but its plan grants no connections. Add connections: [<name>:<access>] to agent.yaml and build again` | The plan has no `connections` block | Grant the connection in `agent.yaml` |
| `the connection is not granted: <agent> runs tool <tool> on connection <name> with <access> access, which agent.yaml does not grant. Add <name>:<access> under connections and build again` | The connection is not granted, or only at the other access | Add the grant at the tool's access |

## Hosts in live mode

In live mode, after the grant, every host a tool step names must be one of its connection's own compiled hosts in `.baori/connections.json`, by exact name. The same check guards every request and redirect a live connection sends. Fakes mode never reaches a host.

| Sentence | Cause | Fix |
| --- | --- | --- |
| `tool <tool>: the host is refused: connection <name> may reach only <hosts>, not <host>. Add the host to its hosts in config/connections.ts and build again` | A host outside the connection's hosts, a subdomain, another connection's host or a redirect target | List the host on the connection |
| `tool <tool>: the host is refused: connection <name> may not reach the address <ip>, only the host names it lists` | An IP literal | Name the host |
| `tool <tool>: the host is refused: connection <name> lists no hosts, so it reaches nothing, not even <host>` | A connection with no hosts | Use an http connection with hosts |
| `the host is refused: tool <tool> names the hosts <hosts> but no connection, so it reaches nothing. Declare the connection on the tool and build again` | A tool step that names hosts but no connection (`ErrHostRefused`) | Declare the connection on the tool |
| `the connection is not declared: tool <tool> runs on connection <name>, which the connections file does not declare. Run baori build and start the guard again` | A step naming a connection the compiled file does not declare (`ErrUnknownConnection`) | Run `baori build` and restart the guard |
| `no connections file: tool <tool> runs on connection <name>, but the guard was started with no connections file. Run baori build and start the guard with --connections` | `--connections` names no readable file | Run `baori build` |
| `the run has <left> left of its <limit> budget, and step <step> could cost up to <worst>, so it was not sent to a model and the run ends as failed` | A model call whose worst case does not fit what the run has left | Raise the budget in agent.yaml, or opt in to `budget.park` |
| `the month budget of <agent> refuses the run before any step: the agent has <spent>` | The agent's month is spent, or its spend record cannot be read | Wait for the next UTC month, raise the month budget, or repair `.baori/spend.jsonl` |
| `the run has taken <n> of its <n> steps, so step <step> goes no further and the run ends as failed` | A steps or time limit | Raise the limit in agent.yaml or give the step a fallback |
| `the raise was refused: a new <field> limit must be above the <spent> spent so far and at most <most>, the highest this agent allows` | A budget raise out of range | Raise within `park.most` |
| `the run already moved on` | A budget answer after the first, or for a run not parked at its budget | Read the run |
