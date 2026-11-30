import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

// Tracker conditions of changes 01M8K7EYPFHJF48BTYHT9ZJTBM (F1 to F3) and
// 01M8KW7PDSJQEJRMSQZ3QBXH77 (F4 to F10). They check what is present, never a
// comparison with the branch they were written on, so they hold after a merge.

const repo = fileURLToPath(new URL('..', import.meta.url))
const read = (path: string): string => readFileSync(join(repo, path), 'utf8')

const CHANGE_A = '01M8K7EYPFHJF48BTYHT9ZJTBM'
const CHANGE_B = '01M8KW7PDSJQEJRMSQZ3QBXH77'
const ENTRY_A = `## 2026-11-29: Meeting Follow-up, F1 Approve, F2 Refuse and F3 Change on fakes (change ${CHANGE_A})`
const ENTRY_B = `## 2026-11-29: Meeting Follow-up, F4 to F10 on fakes (change ${CHANGE_B})`
/** The long dash character, written as a code so this file holds none. */
const EM_DASH = new RegExp(String.fromCharCode(0x2014), 'u')
const PLAY = 'test/meeting-follow-up-play.test.ts'
const FILES_B = [
  'test/meeting-follow-up-faults.test.ts',
  'test/meeting-follow-up-overnight.test.ts',
  'test/meeting-follow-up-lost-answer.test.ts',
  'test/meeting-follow-up-signin.test.ts',
]

/** The test titles of a play test file, as written in it. */
const titles = (path: string): string[] =>
  [...read(path).matchAll(/void test\(\s*'([^']+)'/gu)].map((found) => found[1] ?? '')

/** One dated section of the decisions log, from its heading to the next one. */
function entry(heading: string): string {
  const log = read('docs/decisions-during-build.md')
  assert.equal(log.split('\n').filter((line) => line === heading).length, 1, heading)
  const from = log.indexOf(`${heading}\n`)
  const next = log.indexOf('\n## ', from + 1)
  return log.slice(from, next < 0 ? undefined : next)
}

// @obligation AC-8
void test('AC-8: progress.md has the F1 to F3 section with the change, F1 to F3 and the play test names', () => {
  const now = read('docs/progress.md')
  assert.match(now, new RegExp(`^\\*\\*Last updated:\\*\\* .*change ${CHANGE_A}`, 'mu'))
  const at = now.indexOf('### 2026-11-29, Meeting Follow-up: F1 Approve')
  assert.ok(at > 0, 'progress.md has no F1 to F3 section')
  const stop = now.indexOf('\n### ', at + 1)
  const section = now.slice(at, stop === -1 ? undefined : stop)
  assert.ok(section.includes(CHANGE_A))
  for (const scenario of ['F1 Approve', 'F2 Refuse', 'F3 Change'])
    assert.ok(section.includes(`**${scenario}:** Built on fakes`), scenario)
  for (const title of titles(PLAY)) assert.ok(section.includes(title), title)
  assert.match(now, /^\| L3 +\| Five example agents to copy/mu)
})

// @obligation AC-8
void test('AC-8: launch scope row L3 names five examples, the meeting follow-up among them', () => {
  const row = read('docs/launch-scope.md')
    .split('\n')
    .find((line) => line.startsWith('| L3 '))
  assert.ok(row !== undefined, 'the launch scope has no L3 row')
  assert.match(row, /\| Five example agents to copy/u)
  for (const name of [
    'acme-shop',
    'support-triage',
    'lead-follow-up',
    'meeting-follow-up',
    'ask-the-handbook',
  ])
    assert.ok(row.includes(`\`examples/${name}\``), name)
  assert.match(row, /L3 names four examples/u)
  assert.match(row, /L3 names five examples/u)
})

// @obligation AC-8
void test('AC-8: the decisions log has the F1 to F3 entry once, with both rulings, the chief rulings and the builder choices', () => {
  const added = entry(ENTRY_A)
  const rulings = [
    'D-01M8K823ZCQFCYAB2R9QPKSXFX (accepted), bind.Apply',
    'D-01M8K823ZVEJ9YCBAR9K72VEJE (accepted), checkLimit',
    'Console form (accepted)',
    'A moved meeting (accepted)',
    'End at or before start (accepted)',
    'Email approved, invite refused (accepted)',
    'Attendee-only recipients (accepted)',
    'This log (accepted)',
  ]
  const choices = [
    'The changeKinds shape.',
    'PickSlot is a code step.',
    'The agent folder name.',
    'The time order refusal reuses the raised-change error.',
  ]
  for (const line of [...rulings, ...choices]) assert.ok(added.includes(`- **${line}`), line)
  assert.doesNotMatch(added, EM_DASH)
})

// @obligation AC-24
void test('AC-24: progress.md has the F4 to F10 section with the change, the date, each scenario and every play title', () => {
  const now = read('docs/progress.md')
  assert.match(
    now,
    new RegExp(`^\\*\\*Last updated:\\*\\* .*29 November 2026 \\(change ${CHANGE_B}`, 'mu'),
  )
  const heading = `### 2026-11-29, Meeting Follow-up: F4 to F10 on fakes (change ${CHANGE_B})`
  const at = now.indexOf(heading)
  assert.ok(at > 0, 'progress.md has no F4 to F10 section')
  assert.equal(now.split('\n').filter((line) => line === heading).length, 1)
  const end = now.indexOf('\n### ', at + 1)
  const section = now.slice(at, end < 0 ? undefined : end)
  for (const scenario of [
    'F4 Change',
    'F5 Wrong',
    'F6 Bad',
    'F7 Overnight',
    'F8 Lost',
    'F9 Withdrawn',
    'F10 Two',
  ])
    assert.match(section, new RegExp(`\\*\\*${scenario}[^*]*:\\*\\* Built on fakes`, 'u'), scenario)
  assert.match(section, /\*\*Still open:\*\*/u)
  const all = FILES_B.flatMap((file) => titles(file))
  assert.equal(all.length, 7)
  for (const title of [...all, ...titles(PLAY).filter((title) => title.startsWith('AC-14'))])
    assert.ok(section.includes(title), title)
  assert.match(
    read(PLAY),
    /\/\/ @obligation AC-18\n\/\/ @obligation AC-14|\/\/ @obligation AC-14\n\/\/ @obligation AC-18/u,
  )
})

// @obligation AC-24
void test('AC-24: the real agent test plan marks F1 to F3 and F4 to F10 built on fakes and leaves the scenario rows as they were', () => {
  const now = read('docs/real-agent-test-plan.md')
  const step = now.slice(
    now.indexOf('1. **Locally**'),
    now.indexOf('2. **Locally, with the real tools.**'),
  )
  assert.match(step, /\*\*F1, F2 and F3: built locally on fakes\*\*/u)
  assert.ok(step.includes(CHANGE_A) && step.includes(PLAY))
  assert.match(step, /F4 to F10 are built in the next bullet/u)
  assert.match(step, /\*\*F4 to F10: built locally on fakes\*\*/u)
  assert.ok(step.includes(CHANGE_B))
  for (const file of FILES_B) assert.ok(step.includes(file), file)
  const rows = now.split('\n').filter((line) => /^\| F\d+ +\|/u.test(line))
  assert.equal(rows.length, 10)
  assert.equal(
    createHash('sha256').update(rows.join('\n')).digest('hex'),
    '5b98d3794916b217927ae585052613d6dbf6da492f696d2c2d44edaf170ca122',
  )
})

// @obligation AC-24
void test('AC-24: the decisions log has the F4 to F10 entry once, with the rulings and builder choices, and no em dash', () => {
  const added = entry(ENTRY_B)
  assert.match(added, /High Table chief ruled on the owner's behalf/u)
  assert.match(added, /every ruling was auto-accepted/u)
  for (const line of [
    'F4 wording (accepted).',
    'F9 Option A (accepted).',
    'F9 supersedes in part (accepted).',
    'F9 sentence on fakes (accepted).',
    'F8 (accepted).',
    'F9 outcome (accepted).',
    'F5 (accepted).',
    'Numbering (accepted).',
    'Dev tests (accepted).',
    'Helpers split.',
    'The AI fake puts the notes in the body.',
    'The lost answer is a throwing fake in a copy only.',
    'F8 counts send attempts.',
    'F7 reminder.',
    'Sends counted by step name.',
    'WithdrawAll keeps deleting on fakes (debt).',
  ])
    assert.ok(added.includes(`- **${line}**`), line)
  assert.doesNotMatch(added, EM_DASH)
})

// @obligation AC-24
void test('AC-24: every decisions log entry before the F4 to F10 entry is byte-identical', () => {
  const log = read('docs/decisions-during-build.md')
  const earlier = log.slice(0, log.indexOf(`${ENTRY_B}\n`))
  assert.equal(
    createHash('sha256').update(earlier).digest('hex'),
    'c2194811824d0883552f0749aab377ceb480b334cff65668db2ce76b6a8c00f3',
    'an earlier entry of the decisions log changed',
  )
})
