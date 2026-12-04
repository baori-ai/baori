import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { goProofs } from './go-proofs/runner.js'

// Docker pass fixes of how the guard ends, stops and resumes runs (P3-04, P3-05, P3-06, P4-01).

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const engine = 'internal/engine/'

/** The Go tests that prove each criterion, keyed by the criterion and what it proves; one go test run. */
goProofs({
  // @obligation AC-1101
  'AC-1101: a run left running by a guard started again inside the lease resumes once the lease lapses':
    [
      'cmd/guard/TestAC1101ARunLeftRunningByAGuardStartedAgainInsideTheLeaseResumesOnceTheLeaseLapses',
    ],
  // @obligation AC-1102
  'AC-1102: a write sent right before a crash is sent again only under its own id, inside retention, or parks':
    [
      `${engine}TestAC1102AResumedRunRetriesAWriteSentBeforeTheCrashUnderTheSameOperationID`,
      `${engine}TestAC1102AResumedRunParksAWriteSentBeforeTheCrashThatCannotBeRetriedSafely`,
    ],
  // @obligation AC-1103
  'AC-1103: a clean stop leaves the run in flight running with its lease freed, and the next start resumes it':
    [
      'cmd/guard/TestAC1103ACleanStopLeavesTheRunInFlightRunningWithItsLeaseFreedAndTheNextStartResumesIt',
      `${engine}TestAC1103AWaitCutOffByACleanStopStaysRunningAndResumesAsTheSameRun`,
      `${engine}TestAC1103ACleanStopInAnAfterWaitOrARetryWaitLeavesTheRunToResume`,
    ],
  // @obligation AC-1104
  'AC-1104: a failed tool, a gate not read and a refused write each end the run with RUN_ERROR tool_failed':
    [
      `${engine}TestAC1104AFailedToolAGateNotReadAndARefusedWriteEachEndTheRunWithACatalogCode`,
      `${engine}TestAC1104AStepWhoseTicketExpiredKeepsItsOwnCode`,
    ],
  // @obligation AC-1104
  'AC-1104: a run its budget or month budget stopped ends budget_reached, and a failed output request output_failed':
    [
      `${engine}TestAC1104ARunItsBudgetOrMonthBudgetStoppedEndsWithBudgetReached`,
      `${engine}TestARunWhoseOutputCannotBeAskedFails`,
    ],
  // @obligation AC-1105
  'AC-1105: every run error code is described word for word as the catalog says (TestAC29)': [
    'internal/store/TestAC29EveryRunErrorCodeIsDescribedAsTheCatalogSays',
  ],
})

// The run error codes table of the catalog, by code.
const catalogCodes = (): Map<string, string> => {
  const text = readFileSync(join(root, 'docs/modules/guard/error-catalog.md'), 'utf8')
  const section = (text.split('## Run error codes')[1] ?? '').split('\n## ')[0] ?? ''
  const rows = new Map<string, string>()
  for (const match of section.matchAll(/^\| `([a-z_]+)` +\| (.+?) +\|$/gmu)) {
    rows.set(match[1] ?? '', match[2] ?? '')
  }
  return rows
}

// The sentence codes.go gives a code, its string pieces joined.
const guardWords = (code: string): string => {
  const text = readFileSync(join(root, 'runtime/internal/store/codes.go'), 'utf8')
  const start = text.indexOf(`"${code}":`)
  assert.notEqual(start, -1, `codes.go describes ${code}`)
  const entry = text.slice(start + code.length + 3, text.indexOf('",\n', start) + 1)
  return [...entry.matchAll(/"((?:[^"\\]|\\.)*)"/gu)].map((piece) => piece[1]).join('')
}

// @obligation AC-1105
void test('AC-1105: tool_failed and guard_stopped have the same one sentence in codes.go and the catalog', () => {
  const rows = catalogCodes()
  for (const code of ['tool_failed', 'guard_stopped', 'budget_reached', 'output_failed']) {
    const words = rows.get(code) ?? ''
    assert.notEqual(words, '', `the catalog lists ${code}`)
    assert.equal(guardWords(code), words, code)
    assert.equal(words.split('. ').length, 1, `${code} is one sentence`)
  }
  assert.match(rows.get('guard_stopped') ?? '', /could not be resumed/u)
})
