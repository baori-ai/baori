import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { compile, refuses } from './__fixtures__/compile.js'

/** The table the guard's test reads too, with the sentence stored once. Only rows a flow can express name a fixture. */
interface Row {
  name: string
  compiled?: string
  sentence: string
}

const table = new URL('../../../runtime/internal/plan/testdata/sibling-reads.json', import.meta.url)
const rows = (JSON.parse(readFileSync(table, 'utf8')) as Row[]).filter(
  (row) => row.compiled !== undefined,
)

void test('the table of sibling reads has rows a flow can express', () => {
  assert.ok(rows.some((row) => row.sentence !== '') && rows.some((row) => row.sentence === ''))
})

for (const row of rows) {
  void test(`the compiler agrees with the guard on ${row.name}`, async () => {
    const run = compile('flows/wiring.ts', row.compiled ?? '')
    if (row.sentence === '') {
      await run
      return
    }
    assert.equal(await refuses(run, 'sibling-read'), row.sentence)
  })
}
