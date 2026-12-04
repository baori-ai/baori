import assert from 'node:assert/strict'
import { test } from 'node:test'

import { refuses } from './__fixtures__/compile.js'
import { grantingSourceTool } from './connectors/grant-error-cases.js'

// @obligation AC-1005
void test('AC-1005: the build refuses an agent grant of notion/read-blocks, a source-only tool, and names it', async () => {
  const message = await refuses(grantingSourceTool()(), 'connector-grant-source-only')
  assert.match(
    message,
    /grants helper the tool notion\/read-blocks, which its connection reads only as a knowledge set's source/,
  )
  await refuses(grantingSourceTool('notion/search-pages')(), 'connector-grant-source-only')
})
