import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const read = (file: string): string =>
  readFileSync(fileURLToPath(new URL(`../${file}`, import.meta.url)), 'utf8')
const debt = (id: string): string => read(`docs/instructions/tech-debt/TD-${id}.md`)

const SEALED = 'docs/design/first-slice-v3.md'
const STOPS = ['optional step', '`orUse`', 'catches its own denial']
const OPEN_ENTRIES = {
  '01M6NTKT6T0PN4SD5H3MPKFKV9': 'before the living view work',
}
const CLOSING_WORDS = [
  '(===, <, a bare boolean)',
  'an amount held as text',
  'another order id or recipient',
  'a number under the line',
  'a lying tool result',
  'one new tech-debt entry',
]
const FIRST_SLICE_PAGES = [SEALED, 'docs/decisions-during-build.md']

const CLOSED_ROUTES = [
  'TestAC1ALyingToolResultAsksAPersonInLiveMode',
  'TestAC2AWrongValueAlreadyInTheDataAsksAPersonInLiveMode',
  'TestOnFakesALyingToolResultStillClearsASkip',
  'TestAC3ASecondWriteAfterASkipIsRefusedWhateverItHolds',
  'TestAC4ALaterWriteAfterAGroupFalseSkippedItsApprovalIsRefused',
  'TestAC5AFallbacksOwnFieldAfterASkipIsRefusedWhateverItHolds',
]
const LIVE_DENIAL_PROOFS = [
  'TestAC1InLiveModeADeniedWriteParksWithNoFallback',
  'TestAC2OnFakesADeniedWriteOpensItsFallback',
]
const NUDGE_PROOFS = [
  'TestAC1TheRefundsReminderAndEscalationReachPeopleOnceBeforeItStops',
  'TestAC2AnApprovalAnsweredBeforeItsReminderIsNeverNudged',
  'TestAC3ARunWhoseDriveIsBusyIsRemindedWithoutTheSweepWaiting',
]
const MISDECLARED_READ = 'TestOpenRouteOnFakesOnlyAPlainStepMisdeclaredAsAReadRuns'

void test('AC-32: the routes TD is closed with a proof per route, and the misdeclared read is closed for live mode with its fakes-only pin', () => {
  assert.match(debt('01M6NTKQPM705NT2X6K7FVV01V'), /^status: "closed"$/m)
  const closed = debt('01M6PS23KMSZ2X5NFE6V9VJV53')
  assert.match(closed, /^status: "closed"$/m)
  const tests =
    read('runtime/internal/engine/skip_open_routes_test.go') +
    read('runtime/internal/engine/fallback_line_test.go')
  for (const name of CLOSED_ROUTES) {
    assert.ok(closed.includes(name), name)
    assert.ok(tests.includes(`func ${name}(`), name)
  }
  const misread = debt('01M6ZFH7QSHCN0Y1YAJRGKY1FB')
  assert.match(misread, /^status: "closed"$/m)
  assert.match(misread, /^closed_reason: "Closed for live mode/m)
  assert.ok(misread.includes(MISDECLARED_READ))
  assert.ok(tests.includes(`func ${MISDECLARED_READ}(`))
  assert.match(debt('01M6PS24814ETGHPAQYT41T2W4'), /^status: "open"$/m)
  const overview = read('docs/instructions/tech-debt/overview.md')
  assert.ok(!overview.includes('TD-01M6NTKQPM705NT2X6K7FVV01V'))
  assert.ok(!overview.includes('TD-01M6PS23KMSZ2X5NFE6V9VJV53'))
  assert.ok(!overview.includes('TD-01M6ZFH7QS'))
  assert.equal(misread.split('\n## What\n').length, 2)
  assert.ok(!misread.includes('TestOpenRouteAPlainStepMisdeclaredAsAReadRuns'))
  const design = read(SEALED)
  assert.ok(design.includes('sealed ahead of step 8 by the two-process design'))
  assert.ok(design.includes('so live mode must not ship on it'))
})

void test('AC-46: the engine folder entry is closed at 12 source files and leaves the overview', () => {
  const engineFolder = debt('01M6NTKRZ1MQTXD0JH29FQ5H6E')
  assert.match(engineFolder, /^status: "closed"$/m)
  assert.match(engineFolder, /^closed_reason: "The engine folder holds 12 source files/m)
  const overview = read('docs/instructions/tech-debt/overview.md')
  assert.ok(!overview.includes('TD-01M6NTKRZ1MQTXD0JH29FQ5H6E'))
})

void test('AC-46: both entries are closed with their limits named, and the new entries still due are open', () => {
  const trusted = debt('01M6KB1M5QFV59YJV1SDW6ZXWX')
  assert.match(trusted, /^status: "closed"$/m)
  for (const words of CLOSING_WORDS) assert.ok(trusted.includes(words), words)
  const deadline = debt('01M6KW9Y2QK28M1Q7K6JYGRNXT')
  assert.match(deadline, /^status: "closed"$/m)
  assert.ok(deadline.includes('remindAfter and escalateAfter stay unread'))
  for (const [id, words] of Object.entries(OPEN_ENTRIES)) {
    const entry = debt(id)
    assert.match(entry, /^status: "open"$/m, id)
    assert.ok(entry.includes(words), `${id}: ${words}`)
  }
  assert.ok(debt('01M6H4M6S7V5E6KKTX2KXD9AEE').includes('`>=`, `<`, `<=`, `===` and `!==`'))
})

void test('the live-mode denial entry is closed with the test proving each mode', () => {
  const denial = debt('01M6NTKSJW36BR4AV170CM391A')
  assert.match(denial, /^status: "closed"$/m)
  for (const name of LIVE_DENIAL_PROOFS) assert.ok(denial.includes(name), name)
  assert.ok(
    !read('docs/instructions/tech-debt/overview.md').includes('TD-01M6NTKSJW36BR4AV170CM391A'),
  )
})

void test('the reminders entry is closed with the tests proving each reminder and escalation', () => {
  const nudges = debt('01M6NTKRAX4XFX7TXPFBR7B7H4')
  assert.match(nudges, /^status: "closed"$/m)
  for (const name of NUDGE_PROOFS) assert.ok(nudges.includes(name), name)
  assert.ok(
    !read('docs/instructions/tech-debt/overview.md').includes('TD-01M6NTKRAX4XFX7TXPFBR7B7H4'),
  )
})

void test('AC-46: the docs state N-1, N-2 and the promise words of FR-39', () => {
  const promise = 'a seat belt for trusted code, not a guarantee against malicious code'
  for (const page of FIRST_SLICE_PAGES) {
    const text = read(page)
    assert.ok(text.includes(promise), page)
    assert.ok(text.includes('"no external effects"'), page)
    for (const limit of STOPS) assert.ok(text.includes(limit), `${page}: ${limit}`)
  }
  const design = read(SEALED)
  assert.ok(design.includes('sealed ahead of step 8 by the two-process design'))
  assert.ok(design.includes('so live mode must not ship on it'))
  const guard = read('docs/modules/guard/features/guard-command/technical.md')
  assert.ok(guard.includes('None of the 24 test functions'))
  assert.ok(guard.includes('the 16 tests of deliberately broken answers'))
  assert.ok(read('packages/baori/api.md').includes(promise))
})
