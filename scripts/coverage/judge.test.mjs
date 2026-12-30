// The one test of the run that judges merged coverage: it puts the raw files of every slice where Node is about to read
// its own, so Node's code counts them and applies the floor. Only scripts/coverage-merge.mjs runs it.
import { cpSync } from 'node:fs'
import process from 'node:process'
import { test } from 'node:test'

test('the coverage of every slice is handed to Node', () => {
  cpSync(process.env.BAORI_COVERAGE_RAW, process.env.NODE_V8_COVERAGE, { recursive: true })
})
