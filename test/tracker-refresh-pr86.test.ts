import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const repo = fileURLToPath(new URL('..', import.meta.url))
const read = (file: string): string => readFileSync(join(repo, file), 'utf8')
const progress = read('docs/progress.md')

const section = (text: string, heading: string): string => {
  const start = text.indexOf(heading)
  assert.ok(start >= 0, `missing section ${heading}`)
  const rest = text.slice(start + heading.length)
  const next = rest.search(/\n### /)
  return next < 0 ? rest : rest.slice(0, next)
}

const phaseIStatus = (id: string): string => {
  const table = section(progress, '## Phase I')
  const header = table.split('\n').find((line) => line.startsWith('| ID')) ?? ''
  const column = header
    .split('|')
    .map((cell) => cell.trim())
    .indexOf('Status')
  const pattern = new RegExp(`^\\| ${id.replace('.', '\\.')} +\\|`)
  const row = table.split('\n').find((line) => pattern.test(line))
  assert.ok(row !== undefined, `no Phase I row ${id}`)
  return (row.split('|')[column] ?? '').trim()
}

const RENAMES: readonly (readonly [string, string])[] = [
  ['status', 'project_status'],
  ['release', 'release_propose'],
  ['rollback', 'release_rollback_propose'],
  ['fix_it', 'fix_propose'],
  ['fix_it_tries', 'fix_try_list'],
  ['run_log', 'run_log_list'],
]

const latest = section(progress, '### 2026-11-28, PR 86 and this change')

// @obligation AC-41
void test('AC-41: I5 to I35 read Built and the dated PR 86 section exists', () => {
  const numbered = Array.from({ length: 31 }, (_, n) => `I${String(n + 5)}`)
  for (const id of [...numbered, 'I5.1', 'I13.1']) assert.match(phaseIStatus(id), /^Built/, id)
  assert.equal(phaseIStatus('I31.1'), 'Decided (withdrawn)')
})

// @obligation AC-42
void test('AC-42: the six renames and the freed Egret steps appear, and B10 no longer says nothing parks', () => {
  for (const [from, to] of RENAMES) {
    assert.ok(latest.includes(`\`${from}\``), from)
    assert.ok(latest.includes(`\`${to}\``), to)
  }
  for (const step of ['12.8', '13.7', '8.13']) assert.ok(latest.includes(step), step)
  const b10 = progress.split('\n').find((line) => line.startsWith('| B10 ')) ?? ''
  assert.doesNotMatch(b10, /no model step parks on a callback yet/)
  assert.match(b10, /\| Built +\|/)
})

// @obligation AC-43
void test('AC-43: one section lists the freed steps and says old names answer tool_renamed for one release', () => {
  assert.match(latest, /Frees Egret 12\.8/)
  assert.match(latest, /`tool_renamed`/)
  assert.match(latest, /one npm release/)
})

// @obligation AC-44
void test('AC-44: the rename note names the Egret steps it affects', () => {
  assert.match(latest, /13\.7 \(Go live from the comparison view/)
  assert.match(latest, /rollback button \(AF-R53\)/)
})

// @obligation AC-46
void test('AC-46: the remaining-build B10 line says background mode parks and the other rulings stay', () => {
  const plan = read('docs/design/remaining-build.md')
  assert.match(plan, /OpenAI model step in background mode parks and resumes on its callback/)
  assert.match(plan, /Anthropic and compatible drivers keep no background mode/)
})

// @obligation AC-37
void test('AC-37: the 10,000 item run is recorded in the closed NFR-4 entry, within 300 s', () => {
  const entry = read('docs/instructions/tech-debt/TD-01M7SXQT2PFBD1QXCE230HNHQR.md')
  assert.match(entry, /^status: "closed"$/m)
  const measured = /the three runs of the scale mode took ([\d.]+) s/.exec(entry)
  assert.ok(measured !== null, 'no measured time in the entry')
  const seconds = Number(measured[1] ?? 'NaN')
  assert.ok(seconds <= 300, `measured ${String(seconds)} s`)
  assert.match(entry, /peak memory \(maximum resident set\) was \d+ MB/)
})
