import assert from 'node:assert/strict'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { momoBuiltinTools } from '../src/index.js'

const file = join(import.meta.dirname, '../baori-tools.json')
const text = `${JSON.stringify({ tools: momoBuiltinTools() }, null, 2)}\n`

void test('baori-tools.json keeps the tools Momo calls, as the build reads them', () => {
  if (process.env.BAORI_WRITE_TOOLS === '1') writeFileSync(file, text)
  assert.equal(
    readFileSync(file, 'utf8'),
    text,
    'run BAORI_WRITE_TOOLS=1 npx tsx --test packages/momo/test/tools-file.test.ts to write it',
  )
})
