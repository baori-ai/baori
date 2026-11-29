import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

// Tracker conditions of change 01M8K7EYPFHJF48BTYHT9ZJTBM (slice W3).
// @obligation AC-8

const repo = fileURLToPath(new URL('..', import.meta.url))
const read = (path: string): string => readFileSync(join(repo, path), 'utf8')
const git = (...args: string[]): string =>
  execFileSync('git', args, { cwd: repo, encoding: 'utf8', maxBuffer: 2 ** 26 })

const CHANGE = '01M8K7EYPFHJF48BTYHT9ZJTBM'
const ENTRY = `## 2026-11-29: Meeting Follow-up, F1 Approve, F2 Refuse and F3 Change on fakes (change ${CHANGE})`
const PLAY = 'test/meeting-follow-up-play.test.ts'

/** The commit this branch grew from, so the trackers are compared with what was there before. */
function base(): string {
  try {
    return git('merge-base', 'HEAD', 'main').trim()
  } catch {
    return 'HEAD'
  }
}

/** A file as it was where this branch began. */
const before = (path: string): string => git('show', `${base()}:${path}`)

/** The rows of the Agent 2 scenario table, by scenario id. */
const scenarios = (text: string): Map<string, string> =>
  new Map(
    [...text.matchAll(/^\| (F\d+) +\|.*$/gmu)].map((found) => [found[1] ?? '', found[0]] as const),
  )

/** The test titles of the play test, as written in it. */
const titles = (): string[] =>
  [...read(PLAY).matchAll(/void test\(\s*'([^']+)'/gu)].map((found) => found[1] ?? '')

// @obligation AC-8
void test('AC-8: progress.md has the Meeting Follow-up section with the change, the date, F1 to F3 and the play test names', () => {
  const now = read('docs/progress.md')
  assert.match(
    now,
    new RegExp(`^\\*\\*Last updated:\\*\\* 29 November 2026 \\(change ${CHANGE}`, 'mu'),
  )
  const at = now.indexOf(`### 2026-11-29, Meeting Follow-up`)
  assert.ok(at > 0, 'progress.md has no Meeting Follow-up section')
  const section = now.slice(at)
  assert.ok(section.includes(CHANGE))
  for (const scenario of ['F1 Approve', 'F2 Refuse', 'F3 Change'])
    assert.ok(section.includes(`**${scenario}:** Built on fakes`), scenario)
  assert.equal(titles().length, 6)
  for (const title of titles()) assert.ok(section.includes(title), title)
  assert.match(now, /^\| L3 +\| Four example agents to copy/mu)
})

// @obligation AC-8
void test('AC-8: the real agent test plan marks F1 to F3 built locally on fakes and leaves F4 to F10 as they were', () => {
  const now = read('docs/real-agent-test-plan.md')
  const step = now.slice(
    now.indexOf('1. **Locally**'),
    now.indexOf('2. **Locally, with the real tools.**'),
  )
  assert.match(step, /\*\*F1, F2 and F3: built locally on fakes\*\*/u)
  assert.ok(step.includes(CHANGE) && step.includes(PLAY))
  assert.match(step, /F4 to F10 are not built yet/u)
  const was = scenarios(before('docs/real-agent-test-plan.md'))
  const kept = scenarios(now)
  for (let n = 1; n <= 10; n += 1) assert.equal(kept.get(`F${String(n)}`), was.get(`F${String(n)}`))
})

// @obligation AC-8
void test('AC-8: launch scope row L3 names four examples, the meeting follow-up among them', () => {
  const row = read('docs/launch-scope.md')
    .split('\n')
    .find((line) => line.startsWith('| L3 '))
  assert.ok(row !== undefined, 'the launch scope has no L3 row')
  assert.match(row, /\| Four example agents to copy/u)
  for (const name of ['acme-shop', 'support-triage', 'lead-follow-up', 'meeting-follow-up'])
    assert.ok(row.includes(`\`examples/${name}\``), name)
  assert.match(row, /L3 names four examples/u)
})

// @obligation AC-8
void test('AC-8: the decisions log only grew, by one dated section that records both rulings, the chief rulings and the builder choices', () => {
  const was = before('docs/decisions-during-build.md')
  const now = read('docs/decisions-during-build.md')
  assert.ok(now.startsWith(was), 'an earlier entry of the decisions log changed')
  const added = now.slice(was.length)
  assert.equal(added.match(/^## /gmu)?.length, 1)
  assert.ok(added.trimStart().startsWith(ENTRY), added.slice(0, 200))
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
  assert.doesNotMatch(added, /\u2014/u)
})
