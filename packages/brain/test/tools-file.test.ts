import assert from 'node:assert/strict'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { brainTools, type BrainTool } from '../src/index.ts'

const file = join(import.meta.dirname, '../baori-tools.json')
const withoutConnection = (tool: BrainTool): object =>
  Object.fromEntries(Object.entries(tool).filter(([key]) => key !== 'connection'))
const tools = Object.fromEntries(
  Object.entries(brainTools()).map(([name, tool]) => [
    name.replace(/^baori\//u, ''),
    withoutConnection(tool),
  ]),
)
const text = `${JSON.stringify({ tools }, null, 2)}\n`

void test('baori-tools.json keeps the tools the Brain calls, as the build reads them', () => {
  if (process.env.BAORI_WRITE_TOOLS === '1') writeFileSync(file, text)
  assert.equal(
    readFileSync(file, 'utf8'),
    text,
    'run BAORI_WRITE_TOOLS=1 npx tsx --test packages/brain/test/tools-file.test.ts to write it',
  )
})
