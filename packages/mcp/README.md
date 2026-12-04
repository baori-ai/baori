# @baori/mcp

The Baori MCP server, local only. Its tools follow the MCP tool standard
([`mcp-tool-standard.md`](../../docs/design/mcp-tool-standard.md)): `project_status`, `release_propose`,
`release_rollback_propose`, `fix_propose`, `fix_try_list`, `run_log_list`, `docs_search`, `environment_list`,
`connector_write`, `try_cost_estimate`, `app_create`, `case_save`, `step_explain`, `test_run`, `view_open` and
`band_state_read`. They run the same code the `baori` CLI runs, so the assistant and the terminal do the same thing.
No tool signs: a release or a roll back is proposed, and a person signs it. The AI hands over the facts of a session with `session_receipt_save`; no Stop hook writes them. `fix_propose` fails closed: with no record, or any answer but 200, it says the count is unknown and asks the person. It returns `waiting: true` when the server says a person is needed, and its next step points at `try_cost_estimate`. When Baori is set aside, `tools/list` is empty.

The standard itself now comes from the contract package: `@baori/mcp` imports it from `@baori/contract/mcp-standard` (`./mcp-standard`) and keeps no copy of the rules. The server answers an `initialize` for another protocol revision with its own and lets the host decide. The server set-up library is `baori/deploy`.

```json
{
  "mcpServers": {
    "baori": { "command": "npx", "args": ["baori-mcp"] }
  }
}
```

The server speaks MCP over this process's stdio, in the project folder it starts in. See
[the Egret module page](../../docs/modules/egret/index/summary.md) for the release road the tools follow.

## Install

```sh
npm install @baori/mcp
```
