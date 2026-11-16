# The guard's front door: error catalog

Every refusal the front door answers, with its status, sentence, cause and fix. A refusal never says which part failed and never holds the presented key; the log names the key, the route and the time.

| Status | Sentence | Cause | Fix |
| --- | --- | --- | --- |
| 401, `WWW-Authenticate: Bearer` | `This call needs a valid key. Ask the project's owner for one, or make one with baori key:create.` | No key, a wrong, expired or revoked key, the dev key on a live guard or from another machine, or a key file the guard cannot read | Ask for a key, or make one |
| 403 | `This key may not make this call. Ask for a key that may, or see baori key:create.` | A valid key without `<agent>:run`, `<group>:*` or `operator` for the route; reload or workers without `operator`; a live answer from another machine without `operator` | Ask for a key that may |
| 403 | `no open approver slot is named for this identity or its roles` or `the run's own starter may not approve it` | `POST /api/approvals/{id}` whose `by` names nobody in `.baori/approvers.json` with a slot or role the approval asks for, or names the run's starter; recorded as `approval.answer_refused` | Answer as a listed approver who did not start the run |
| 403 | `An approval is answered on the guard's own machine until approvers can sign in.` | `POST /api/approvals/{id}` from a connection that is not loopback, whatever key it carries; nothing is recorded | Answer on the guard's machine |
| 403 or 401 | The 403 or 401 sentence above | `tools/call` naming no agent routed `mcp` answers as a tool the caller may not call, so a call cannot learn which tools exist | Call a listed tool |
| 403 | `This agent has no http or mcp route, so it cannot be started from outside. Add a route for it in entries/ and build again.` | `POST /api/runs` for an agent with no http or mcp route, after the key check | Route it in `entries/` |
| 429, `Retry-After` | `Too many calls with this key. Try again in <n> seconds.` | The caller's token bucket on the route is empty: it holds `burst` tokens (the count when no burst is set) and refills count tokens per span | Wait the stated time |
| 422 | `This Idempotency-Key was already used for a different request. Send a new key for a new request.` | An http call reusing an `Idempotency-Key` of the same caller and route with a different body, within the repeat window | Send a new key |
| 202, `Idempotent-Replayed: true` | `{"runId": ...}` of the first call | A repeat of an `Idempotency-Key` or a webhook delivery id with the same body, within the repeat window | Nothing: it is the first call's answer |
| 409 | `This key is already starting a run on another guard of this store. Send it again in a moment to get that run.` | Another guard on the same durable store has claimed this `Idempotency-Key` or delivery id and its run has not started yet | Send it again |
| 503 | `The guard cannot reach its store to check this call's repeat key or rate limit, so nothing was sent. Try again in a moment.` | The durable store did not answer a repeat claim or a rate limit take; nothing was started or sent | Retry once the store answers |
| 422 | `reading the routes: the entries file cannot be routed from: this guard runs with --allow-remote, so it refuses an open route; remove .public() and build again` | A reload or a swap that brings in an open route on a guard started with `--allow-remote`; the previous plans and routes stay | Remove `.public()` |
| 422 | `reading the routes: <file>: the entries file cannot be routed from: <problem>` | `POST /api/reload` or a swap with a broken `.baori/entries.json`, including a webhook route with no signing; the previous plans and routes stay | Build again |

`guard serve --allow-remote` refuses to start while `.baori/entries.json` holds an open route: `guard serve: --allow-remote is refused while entries.json holds an open route, since a proxy on this machine makes outside callers look local; remove .public() and build again`. A 409 for an approval already answered reaches only a key that may see its run; any other key gets the 403 above. The `Bearer` scheme is read in any letter case.

At start, a missing or broken `.baori/entries.json` routes nothing and logs one sentence: `nothing is routed, as the entries file cannot be read: run baori build`.

## Webhook deliveries

`POST /webhooks/<source>` answers a signed delivery. A refusal is written to the guard log with its reason and source only, never a header, signature or secret, and writes no event.

| Status | Sentence | Cause | Fix |
| --- | --- | --- | --- |
| 401 | `This delivery could not be verified. Check that the sender signs it with this connection's signing secret, then send it again.` | A missing or malformed signature header, a tampered body, the wrong secret, an unknown scheme, or a timestamp more than 5 minutes old or ahead | Sign with the connection's secret |
| 503 | `This webhook cannot be verified, as its signing secret <KEY> is not set on the guard. Set <KEY> in .env or the environment, then restart the guard.` | The env key the connection names for its signing secret is not set | Set the key |
| 429, `Retry-After` | `Too many deliveries from this sender. Try again in <n> seconds.` | The source's bucket is empty; it is checked before the signature and spent only by a verified delivery | The sender retries later |
| 422 | `This delivery's body is not JSON, so it cannot start a run. Send the event as JSON.` | A verified body that is not JSON | Send JSON |
| 422 | `This delivery does not match the input of the agent: <field path> <rule>. Send a body its input schema accepts.` | A verified body the agent's input schema refuses; the field's value is never echoed | Send the fields the agent takes |
| 400 | `This delivery carries no delivery id, so a retry of it could start a second run. Send it with the delivery id its sender sets.` | A verified delivery with no id in its header or field | Send the id |
| 422 | `This delivery id was already used for a different delivery. Send a new delivery id for a new delivery.` | A delivery id seen within the repeat window with another body | Send a new id |
| 200 | `{"challenge": ...}` | A signed Slack `url_verification`; no run starts | Nothing |
| 413 | `This delivery carries more than 100 events, so it was refused whole and starts no run. Send at most 100 events in one delivery.` | A verified delivery of more than 100 events, on a route with or without `.on` | Send smaller batches |
| 503 | `Not every event of this delivery could start its run, so send the delivery again. The events that already started answer with their runs and start nothing new.` | On a path with `.on` routes, a run that could not be started or recorded for a passing reason, such as a store that did not answer; the other events' runs started | The sender resends; only the missing runs start |
| 202 | `{"runIds": [...]}` | On a path with `.on` routes, the runs the delivery started or, with `Idempotent-Replayed: true`, the runs a resent delivery started first | Nothing |
| 200 | `{"runIds": []}` | On a path with `.on` routes, a delivery none of whose events starts a run: no route subscribes to them, or each is malformed or refused by the agent's input; each is logged by source, type and id | Nothing |

## Run output

A run whose output the agent's output schema refuses ends failed with the code `output_invalid` and the sentence `The output of <agent> does not match its output schema: <field path> <rule>. The output was held back and not stored; fix what the agent returns.` The output is not recorded in `RUN_FINISHED`, the run API, the stream or MCP. A missing or null output is checked the same way, and its field path reads `the value`; only an agent with no output schema has its output not checked.

## Run error codes

A run that ends with an error carries one of these codes. `GET /api/runs/codes` serves each code seen on the caller's runs with its run count and the description below, and the run list's error-code picker shows both. A code not in this table is listed with `No catalog description for this code.` The test `TestAC29EveryRunErrorCodeIsDescribedAsTheCatalogSays` in `runtime/internal/store/codes_test.go` checks this table against the guard.

| Code | Description |
| --- | --- |
| `output_invalid` | The agent's output did not match its output schema, so it was held back and not stored. |
| `worker_unreachable` | The guard could not reach the worker that runs the agent's code. |
| `store_failed` | The guard could not write the run to its store. |
| `guard_stopped` | The guard stopped while the run was still working. |
| `interrupted` | The guard stopped while the run was running, and the run was not resumed. |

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

## MCP connections

The guard reaches the MCP server of an `mcp` connection itself, for `baori build` and `baori connections:record` through `guard mcp list` and `guard mcp call`, and for a live tool step. Each failure is one sentence that starts with `connection <name>:`. No sentence holds the key, a request header or text the server sent. `guard mcp` prints one JSON document with `ok`, and on a failure the `kind` and the `message` below.

| Kind | Sentence | Cause | Fix |
| --- | --- | --- | --- |
| `no-key` | `the key is not set: connection <name> needs <KEY>. Set it in .env or the environment` | An env key the connection reads holds no value in the guard's environment | Set the key |
| `unknown-connection` | `the connection is not an mcp connection: <name>. Name a connection with driver mcp from config/connections.ts and run baori build` | The name is not in the connections file, or its driver is not `mcp` | Name an mcp connection, and build |
| `host` | `connection <name>: the server could not be reached: connection <name>: the host is refused: ...` | The server address is on a host the connection does not list | Build again, so the host of the address is compiled |
| `unreachable` | `connection <name>: the server could not be reached: <network reason>` | No connection to the server, or an address that cannot be read | Check the address and the network |
| `refused` | `connection <name>: the server refused the key or token: it answered with status <status>` | The server answered 401 or 403 | Set a key the server accepts |
| `version` | `connection <name>: the server speaks another MCP version: it offers "<theirs>" and this guard speaks <ours>` | The server agreed to a protocol version other than the guard's | Use a server that speaks the guard's version |
| `timeout` | `connection <name>: the server gave no answer in time: the limit is 30s` | The tool list fetch or one tool call took over 30 seconds. An answer at 30 seconds is taken | Try again, or ask the server's owner |
| `redirect` | `connection <name>: the server answered with a redirect, which is never followed` | A 3xx answer. The other host gets no request and no key | Write the server's final address in config/connections.ts |
| `too-large` | `connection <name>: the server's answer is over the size limit` | An answer over 1 MiB. An answer of exactly 1 MiB is taken | Ask for less in the call |
| `drift` | `connection <name>: the server no longer takes this call as pinned: it answered with the error code <code>` | The server says the tool is unknown or refuses the input shape, so it has drifted from the pin | Run `baori build` again |
| `malformed` | `connection <name>: the server gave an answer that is not MCP: <what>` | A status that is no answer, a body that is not JSON-RPC, a tool list that cannot be read or has more than 100 pages, or an answer to another call | Check that the address is an MCP server |

A usage problem of `guard mcp` (no connection named, arguments that are not a JSON object, a connections file that cannot be read) ends the command with one sentence that names the right form.

## Connector tools in live mode

A tool step whose name carries a connection prefix, `<connection>/<tool>`, is a connector tool. In live mode, after the grant and the hosts, it runs only as `.baori/tools.json` compiled it: the tool is in the table under the step's connection, at the step's access, and the input passes the tool's own input schema. Each refusal comes before any call to a server or the worker. The sentence names where an input breaks the schema and never its value. Fakes mode asks the worker, which answers from the test's fake, the recorded answers or the schema.

| Sentence | Cause | Fix |
| --- | --- | --- |
| `the connector tool is refused: tool <name> is not among the compiled tools of connection <connection>, so it never runs. Run baori build and start the guard again` | The plan names a tool the build did not compile: the plan was edited, or the tools file is older than the plan | Build again |
| `the connector tool is refused: the plan runs tool <name> as a <access>, and the build compiled it as a <access>. Run baori build and start the guard again` | The plan calls a write as a read, or a read as a write | Build again |
| `the connector tool is refused: tool <name> belongs to connection <prefix>, but its step runs on <connection>. Run baori build and start the guard again` | The step's connection is not the one in the tool's name | Build again |
| `the connector tool is refused: tool <name> is a connector tool, but the guard holds no tools file. Run baori build and start the guard with --tools` | The tools file could not be read at start | Build, and start the guard with `--tools` |
| `the guard cannot call this tool live: tool <name> of connection <connection>: <reason>`, where reason is the one the build recorded (a header or cookie parameter, a body that is neither JSON nor a form, a server with a variable) or that it has no https server to call | A live step on an API description or package tool the executor does not express. The refusal comes before any key is read and before any network contact | Change the description so the guard can send it, or play the tool on fakes with `baori dev`; `baori doctor` lists each such tool with this sentence |
| `the connector tool is refused: tool <name> was given an input its schema refuses: <where> <how>` | The input the flow mapped does not pass the tool's input schema | Map an input the schema accepts |
| `the connector tool is refused: the input schema of tool <name> cannot be read: <why>. Run baori build and start the guard again` | The compiled schema uses a keyword the guard does not check | Build again with the baori that matches this guard |

At start, a tools file that cannot be read in live mode holds no tool and logs one sentence: `no connector tool runs, as the tools file cannot be read: run baori build`. A missing tools file is the empty table.

## Live calls of an MCP tool

In live mode the guard makes the call of a tool on an `mcp` connection itself, by the server's own pinned name, and never asks the worker: the worker holds no key and sees no server. The answer is the structured content when the server gives it, or its text under `text`. It is capped at 1 MiB and checked against the pinned output schema. The value of every env key the connection reads is taken out of an answer and replaced by `[<KEY> removed]`, so a server that echoes its request puts no key into an event.

A stated failure fails the step, and a write that got one is known to have sent nothing or to have been refused by the server. Anything else is no usable answer: a read fails, and a write stays unknown and parks the run for a person. An MCP tool declares no idempotency, so a write is never sent a second time.

| Outcome | Sentence | Cause | Fix |
| --- | --- | --- | --- |
| Stated failure, text untrusted | `connection <name>: the server answered tool <tool> with an error, in its own words, which are not trusted: <text>` | The server marked its answer as an error. The `STEP_FINISHED` event is marked untrusted | Read the server's words as outside input |
| Stated failure | `connection <name>: the server no longer takes this call as pinned: it answered with the error code <code>. Run baori build again` | The server says the tool is unknown or refuses the input shape, so it has drifted from the pin | Run `baori build`, then `baori connections:accept <name>` when the diff is right |
| Stated failure | `the call was not sent: ...`, `the key is not set: connection <name> needs <KEY>. Set it in .env or the environment` | The call could not leave: the key is not set, the host is not the connection's own, or the session could not be opened | Set the key, or build again |
| Stated failure | `the connector tool is refused: tool <name> has nothing in this guard that calls it` | The tool is not an MCP tool, or the guard was built with no caller | Build again |
| No usable answer | `no usable answer: connection <name>: the server gave no answer in time: the limit is 30s` | The call took over 30 seconds | Ask the server's owner whether the write happened |
| No usable answer | `no usable answer: connection <name>: the server's answer is refused: it does not match the pinned output schema: <where> <how>` | The answer fails the pinned output schema. The sentence never echoes the answer | Build again; if the server changed its output, accept the change |
| No usable answer | `no usable answer: connection <name>: the server's answer is over the size limit` | An answer over 1 MiB | Ask for less in the call |
| No usable answer | `no usable answer: connection <name>: <any other sentence of the table above>` | A protocol error, a dropped connection or a redirect after the call left | Check the server |

## Connection sign-in

A call of a connection with a `person` sign-in uses the token the guard holds for the run's tenant and actor, or the installation's when the connection does not belong to the end user. Each refusal comes before anything is sent and holds no vendor value, OAuth state or secret. The same sentence shows in run output, `baori doctor` and `baori connect`. See [the sign-in page](../../instructions/connectors/sign-in.md).

| Sentence | Cause | Fix |
| --- | --- | --- |
| `connection <connection> needs <person> to sign in before it can be used: open <address>, then run it again` | The person, or `this guard` for an installation sign-in, has not signed in, or withdrew | Open the address and sign in |
| `connection <connection> needs <person> to sign in again, because the tool refused to renew the sign-in: open <address>, then run it again` | The vendor refused the renewal or answered 401 again after it | Open the address and sign in again |
| `connection <connection> needs a sign-in, and no sign-in link could be made: <why>` | The store could not keep a new link | Check the store, then run again |
| `the vendor could not renew the sign-in: connection <connection> could not renew its sign-in because the tool did not answer; try again in a moment` | The token address was down, slow or answered 5xx during a renewal; the sign-in stays | Run again later |
| `the vendor could not renew the sign-in: another run was renewing the sign-in and this call stopped waiting` | Another run held the renewal lock past the call's own deadline | Run again |
| `the connection needs a sign-in: connection <connection> uses the sign-in of the person who runs the agent, and this run has no person; start it with a person's key` | A run with no key, a system run or a dev run called a connection that belongs to the end user, or the owner asked for a link or a state on it without naming a person. No link is minted | Start the run with a person's key, or name the person with `--as` or `--actor` |
| `connection <connection> has no person sign-in, so there is nothing to sign in to` | The owner asked for a link or a state on a connection that does not sign in by a person | Name a connection with a `person` sign-in |
| `the owner's sign-in commands need the dev key in fakes mode or a key holding operator` | A key without operator called `POST /api/sign-in/{verb}` | Use an operator key, or the dev key on fakes |
| `guard store sign-in <verb>: a running guard holds the store and does not answer at <address>; give its address with --url` | The store is held by a running guard, and nothing answers at the address `guard store sign-in` tried | Give the running guard's address with `--url` |
| `guard store sign-in keep: a running guard holds the store; stop it, then keep the token` | `keep` was asked while a guard holds the store; a token is never sent to a guard over HTTP | Stop the guard, keep the token, start it again |
| `this sign-in link has expired or was already used; ask for a new one` | A link used twice or after about ten minutes | Run `baori connect <connection>` for a new one |
