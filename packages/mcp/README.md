# @baori/mcp

The Baori MCP server, local only. It gives an AI assistant five tools (`status`, `release`, `rollback`, `fix_it` and
`fix_it_tries`) and runs the same code the `baori` CLI runs, so the assistant and the terminal do the same thing.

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
