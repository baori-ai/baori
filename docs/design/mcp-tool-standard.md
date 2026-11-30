# The MCP tool standard (Baori, Egret and Paqad)

**Ruled:** 27 November 2026 by the owner, AF-D166 and AF-D167. Builds on AF-D81 (the MCP holds the logic), AF-D90
(the AI never signs) and AF-D110 (Baori's MCP runs Fix it in every project). See [`ai-first.md`](ai-first.md) item I10
and section 6 question 8.

**For:** every MCP server that Baori, Egret or Paqad ships. Each repository runs the same conformance test against its
own servers. The rules below are the whole standard; the machine copy is `packages/contract/mcp-standard/rules.json`, and
the conformance test reads that file, never this one. A rule changes here first, then in `rules.json`, in the same
pull request.

## Why one standard

The three products meet in one host session through the bundled plugin. An AI that has learned one product's tools
can use the others without guessing. The host asks the person for permission from the safety hints, not from a tool's
name. A write that only proposes keeps every signing key away from the AI (AF-D90). One table of error codes lets the
band, the chat and Egret's buttons all say the same next step.

## The pinned revision

Every server speaks one MCP specification revision: **`2025-06-18`**. Baori's server pins it as `PROTOCOL_VERSION` in
`packages/mcp/src/index.ts`. Egret pins no other revision today (checked on 27 November 2026), so the three products
share this one. The server follows MCP's own lifecycle rule: whatever revision a client asks for in `initialize`
(older, newer, an empty string, not a string, or none at all), the server answers with its own pinned revision and no
error, and the client decides whether it can go on. The server never refuses a revision and never switches to the one
asked for: tools/list and tools/call behave the same after any request. Moving to a later revision is one change
across the three repositories, recorded here first.

## The eight rules (AF-D166)

Each rule has a stable id. `rules.json` holds one entry per id, with the check the conformance test runs.

| Id                | Rule                                                                                                                                                                                                                                                                                                                                                                                                                                                              | What the conformance test checks                                                                                                                                    |
| ----------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `name-shape`      | Names are the thing first, then the action, lower case with underscores: `release_propose`, `run_log_list`. No product prefix (AF-D167).                                                                                                                                                                                                                                                                                                                          | Every name matches `^[a-z][a-z0-9]*(_[a-z0-9]+)+$`, ends in an action word from the table below and does not start with `baori_`, `egret_` or `paqad_`.             |
| `one-action`      | One action per tool. A tool that reads never writes; a tool that proposes one kind of change proposes only that one.                                                                                                                                                                                                                                                                                                                                              | The action word is one of the table below, and the four hints agree with it (a `list` or `read` tool has `readOnlyHint: true`).                                     |
| `described-shape` | Every tool has a title, a description, a strict input shape and an output shape.                                                                                                                                                                                                                                                                                                                                                                                  | `title` and `description` are non-empty; `inputSchema` has `additionalProperties: false`; `outputSchema` is present; every result's `structuredContent` matches it. |
| `four-hints`      | All four safety hints are written out on every tool: `readOnlyHint`, `destructiveHint`, `idempotentHint` and `openWorldHint`. None is left to the host's default.                                                                                                                                                                                                                                                                                                 | `annotations` holds all four as booleans. A tool that proposes a release or a roll back has `destructiveHint: true` and `readOnlyHint: false`.                      |
| `stable-errors`   | Error codes are stable, each with a next step. A tool error is a result with `isError: true` and `structuredContent` `{ code, message, next_step }`; the code is from the table below. JSON-RPC errors stay for protocol faults only.                                                                                                                                                                                                                             | Every error the snapshot records has a code from the table and a non-empty `next_step`.                                                                             |
| `propose-only`    | Writes only propose or submit, and never sign. A `propose` tool returns a proposal a person signs; a `submit` tool sends a record and signs nothing. A person signs a proposal by Touch ID, a passkey or the command they type; no tool reaches the signer for a write or for production (INV-3, INV-4). A read of a test environment's run log may be signed by the silent test key inside `baori/api`, as `baori logs` does; production hands back the command. | No `propose` or `submit` tool's result holds a signature or an envelope, and a static check finds no import of the signer seam in the tools' code.                  |
| `paged-lists`     | Lists are paged. `tools/list` and every `*_list` or search tool take an optional `cursor` and return `next_cursor` when more remain.                                                                                                                                                                                                                                                                                                                              | A list larger than one page returns `next_cursor`; that cursor returns the rest; a made-up cursor returns `cursor_invalid`.                                         |
| `pinned-revision` | One pinned MCP specification revision, the one above. The server answers with its own revision and the client decides.                                                                                                                                                                                                                                                                                                                                            | `initialize` answers with the pinned revision, also when another revision is asked for; it neither refuses nor echoes the requested one.                            |

### Action words

| Action     | Kind                                 | Hints                                                                                                                               |
| ---------- | ------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------- |
| `status`   | read                                 | read only, not destructive, idempotent                                                                                              |
| `read`     | read                                 | read only, not destructive, idempotent                                                                                              |
| `list`     | read, paged                          | read only, not destructive, idempotent                                                                                              |
| `search`   | read, paged                          | read only, not destructive, idempotent                                                                                              |
| `explain`  | read                                 | read only, not destructive, idempotent                                                                                              |
| `estimate` | read                                 | read only, not destructive, idempotent                                                                                              |
| `propose`  | write, proposes only                 | not read only, idempotent, destructive when the proposal changes what serves                                                        |
| `create`   | write, files in the project only     | not read only, not destructive, not idempotent                                                                                      |
| `save`     | write, files in the project only     | not read only, not destructive, idempotent                                                                                          |
| `write`    | write, files in the project only     | not read only, not destructive, not idempotent                                                                                      |
| `run`      | runs local tests or code, no signing | not read only, not destructive, not idempotent                                                                                      |
| `open`     | opens a local view                   | read only, not destructive, idempotent                                                                                              |
| `submit`   | write, sends a record, signs nothing | not read only, not destructive, idempotent through `Idempotency-Key` (a repeat with the same key sends the record once), open world |

`openWorldHint` is true only when the tool reaches past the person's own laptop and server (a public docs site, a
provider's API). Most action words leave it to the tool. An action word that names it fixes it for every tool with that
word: today only `submit`, which is always open world because it sends the record to another product's server
(Egret's `release_submit`).

## Baori's tools renamed (AF-D166)

Old names are removed, not kept as aliases. For one npm release after the first publish, a call with an old name
returns the error `tool_renamed`, whose next step names the new tool. Then the old names are plain unknown tools.
This list breaks Egret's callers and is named in the pull request that lands it.

| Old name       | New name                   | Kind                                         |
| -------------- | -------------------------- | -------------------------------------------- |
| `status`       | `project_status`           | read                                         |
| `release`      | `release_propose`          | write, proposes only, `destructiveHint` true |
| `rollback`     | `release_rollback_propose` | write, proposes only, `destructiveHint` true |
| `fix_it`       | `fix_propose`              | write, proposes only                         |
| `fix_it_tries` | `fix_try_list`             | read, paged                                  |
| `run_log`      | `run_log_list`             | read, paged                                  |

The I10 tools are named by the standard from the start: `docs_search` (paged), `app_create`, `case_save`,
`step_explain`, `test_run`, `view_open`, `environment_list` (paged), `band_state_read`, `connector_write` and
`try_cost_estimate`. The exported list is `TOOL_NAMES` and `TOOL_RENAMES` from `@baori/mcp`
(`packages/contract/mcp-standard/tool-names.json`).

## One server per product (AF-D167)

The bundled plugin starts one MCP server per product: Baori's and the bundled Paqad's (and Egret's in an Egret
project). The host already shows which server a tool belongs to, so a tool name never carries a product prefix.

## Error codes

Each code is stable. The message may change; the code and the meaning of its next step do not.

| Code                  | When                                                         | Next step (plain words)                                                      |
| --------------------- | ------------------------------------------------------------ | ---------------------------------------------------------------------------- |
| `tool_renamed`        | The call used an old tool name.                              | Call the new tool named in the message.                                      |
| `input_invalid`       | The input does not match the tool's input shape.             | Fix the field named in the message and call again.                           |
| `cursor_invalid`      | The cursor is unknown, expired or from another list.         | Call the list again without a cursor.                                        |
| `not_found`           | The thing named in the input does not exist.                 | List the things with the matching `*_list` tool and pick one that exists.    |
| `project_missing`     | No Baori app was found from the working folder.              | Open the folder that holds `baori.config.ts`, or run `baori create`.         |
| `docs_key_unset`      | The docs bundle's public key is empty in this build.         | Install a released `baori`; a development build has no docs key.             |
| `docs_bundle_refused` | The docs bundle failed its signature, shape or serial check. | Reinstall a released `baori` to get a docs bundle that verifies.             |
| `signing_needed`      | The proposal needs a person's signature to go further.       | Ask the person to run the command in the message, or to confirm on the page. |
| `busy`                | Another call on the same project is still running.           | Wait for it to finish, then call again.                                      |
| `internal_error`      | Something failed inside the server.                          | Read the server log named in the message, then try once more.                |

A repository may add a code for its own product. It adds the row here first, with its next step.

## The conformance fixture format (data, not code)

The test is data driven, so Egret and Paqad reuse it without Baori's TypeScript:

- `rules.json`: one entry per rule id above, with its check expressed as data (a name pattern, required hint keys,
  required schema keys, the allowed error codes, the action words and their hints).
- A `tools/list` snapshot: the server's full tool list as JSON, recorded by the repository's own test.
- Per tool assertions: its name pattern, all four hints present, `inputSchema.additionalProperties` false,
  `outputSchema` present, a recorded result whose `structuredContent` matches it, its error codes from the table, and
  cursor paging for list tools.

Baori runs it over `packages/mcp` and over the static tool surface of the runtime agents MCP
(`runtime/internal/mcp`). The dynamic tools the runtime builds from a customer's entries are named by the customer and
are checked for the hints, the shapes and the error table only.

## Paqad's half (a request, not built here)

Paqad applying this standard to its own MCP tools, with no `paqad_` prefix and the same conformance test, is a request
to Paqad (External: Paqad, `ai-first.md` section 7). Baori records it and does not build it. Until Paqad takes it,
the bundle's build checks only Baori's servers.
