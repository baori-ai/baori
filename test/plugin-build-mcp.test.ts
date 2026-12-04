import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

import { proveMcpStarts } from './plugin-build/harness.js'

const scratch = mkdtempSync(join(tmpdir(), 'plugin-build-mcp-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

// @obligation AC-803
void test('AC-803 (P2-02): the MCP server copied into the plugin starts and answers initialize and one tools/call', async () => {
  await proveMcpStarts(scratch)
})
