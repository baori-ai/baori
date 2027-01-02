import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const read = (path: string): string => readFileSync(join(root, path), 'utf8')

/** The commit this change branched from: its decisions file must stay a prefix. */
const BASE = 'd61c6849'

const decisions = read('docs/decisions-during-build.md')
const DATED = '## 2026-12-04: '

/** Every ruled item and record-only item of the spec. */
const ITEMS = [
  'A-03',
  'A-04',
  'A-05',
  'A-06',
  'A-08',
  'A-09',
  'A-10',
  'A-11',
  'A-12',
  'A-13',
  'A-16',
  'A-17',
  'A-18',
  'P2-04',
  'P2-05',
  'P2-07',
  'P2-10',
  'P2-11',
  'P2-12',
  'P3-05',
  'P3-06',
  'P3-07',
  'P3-09',
  'P3-10',
  'P3-13',
  'P3-14',
  'P3-15',
  'P4-01',
  'P4-05',
  'P4-06',
  'P4-07',
  'P4-11',
  'P4-12',
  'P4-14',
  'P4-15',
  'P4-17',
  'P4-20',
  'P4-22',
  'P5-01',
  'P5-02',
  'P5-05',
  'P5-09',
  'P5-10',
  'P5-11',
  'P5-12',
]

/** The text of the one 2026-12-04 entry that opens with an item id. */
const entryOf = (id: string): string => {
  const parts = decisions.split(/^(?=## )/m).filter((p) => p.startsWith(`${DATED}${id} `))
  assert.equal(parts.length, 1, `exactly one 2026-12-04 entry for ${id}`)
  return parts[0] ?? ''
}

// @obligation AC-2001
void test('AC-2001: every ruled and record-only item has one entry dated 2026-12-04 with a reason per lens', () => {
  for (const id of ITEMS) {
    const entry = entryOf(id)
    assert.match(entry, /^Status: accepted/m, id)
    assert.match(entry, /\*\*Chosen:\*\*/, id)
    for (const lens of ['Scalability', 'Maintenance', 'Cost', 'Security', 'Usability']) {
      assert.match(entry, new RegExp(`^- \\*\\*${lens}:\\*\\* \\S`, 'm'), `${id} ${lens}`)
    }
  }
})

// @obligation AC-2001
void test('AC-2001: each superseding or amending entry names the entry it changes', () => {
  assert.match(entryOf('P3-06'), /Supersedes[^\n]*line 1365[^\n]*guard_stopped/)
  assert.match(entryOf('A-04'), /Supersedes[^\n]*warn-only/)
  assert.match(entryOf('A-05'), /Amends D141 and D147/)
  assert.match(entryOf('A-18'), /count and nothing else/)
  assert.match(entryOf('P2-10'), /AF-D22 and I14/)
  assert.match(entryOf('A-13'), /\.1\.14/)
  assert.match(entryOf('A-13'), /\.1\.20/)
  assert.match(entryOf('A-06'), /AF-D165/)
  assert.match(entryOf('P5-05'), /MySQL/)
  assert.match(entryOf('P4-06'), /60 second/)
  assert.match(entryOf('P4-15'), /Remembers/)
})

// @obligation AC-2001
void test('AC-2001: no earlier entry changed, the file only grew at its end', () => {
  const before = execFileSync('git', ['show', `${BASE}:docs/decisions-during-build.md`], {
    cwd: root,
    encoding: 'utf8',
    maxBuffer: 64 * 1024 * 1024,
  })
  assert.ok(decisions.startsWith(before), 'the text up to the base commit is unchanged')
  const added = decisions.slice(before.length)
  const firstHeading = /^## /m.exec(added)
  assert.ok(firstHeading, 'the additions hold entries')
  assert.equal(
    added.slice(firstHeading.index).startsWith(DATED),
    true,
    'additions start with a 2026-12-04 entry',
  )
  for (const heading of added.match(/^## .*$/gm) ?? [])
    assert.ok(/^## \d{4}-\d{2}-\d{2}: /.test(heading) && heading >= DATED, heading)
})

// @obligation AC-2002
void test('AC-2002: the dev docs and the Acme README say runs live in storage/baori.db and outlive a restart', () => {
  const lineOf = (path: string, n: number): string => read(path).split('\n')[n - 1] ?? ''
  for (const [path, n] of [
    ['docs/modules/framework/features/cli/business.md', 31],
    ['docs/modules/framework/features/cli/technical.md', 56],
  ] as const) {
    const line = lineOf(path, n)
    assert.match(line, /storage\/baori\.db/, path)
    assert.match(line, /restart/i, path)
    assert.doesNotMatch(line, /gone/i, path)
  }
  const readme = read('examples/acme-shop/README.md')
  assert.match(readme, /storage\/baori\.db/)
  assert.match(readme, /restart/i)
  assert.doesNotMatch(readme, /runs are gone/i)
})

// @obligation AC-2002
void test('AC-2002: the Acme README names the approver to type and the keys README scopes the memory-key refusal', () => {
  const readme = read('examples/acme-shop/README.md')
  assert.match(readme, /approvers?\.ts|approver/i)
  assert.match(readme, /config\/approvers\.ts|\.baori\/approvers\.json/)
  const keys = read('docs/instructions/keys/README.md')
  assert.match(
    keys,
    /memory key[^\n]*(Postgres|Data API)[^\n]*(only|alone)|(only|alone)[^\n]*(Postgres|Data API)[^\n]*memory key/i,
  )
})

// @obligation AC-2002
void test('AC-2002: ai-first.md follows AF-D165, the amended host-settings scope and the AI-run receipt', () => {
  const design = read('docs/design/ai-first.md')
  assert.doesNotMatch(design, /--app\b/, 'no --app flag: create always writes agents/ (AF-D165)')
  assert.match(design, /git rev-parse --show-toplevel/)
  assert.match(design, /MCP tool[^\n]*receipt|receipt[^\n]*MCP tool/i)
})

// @obligation AC-2002
void test('AC-2002: tech debt lists every non-goal of the change', () => {
  const debt = read('docs/instructions/tech-debt/overview.md')
  assert.match(debt, /TD-01M6SJG01S34A65MMJ06SDG12B/)
  for (const word of [/reconcile/i, /Mollie/i, /scrub hook/i, /multi-tenan/i]) {
    assert.match(debt, word)
  }
  const front = read('docs/instructions/tech-debt/TD-01M902CJDTJEPEQWMS1ET48GYJ.md')
  assert.match(front, /^status: "closed"$/m)
  assert.match(front, /^closed_reason: ".*2 January 2027.*"$/m)
  assert.match(front, /A local TLS front is a settled non-goal/)
})

// @obligation AC-2003
void test('AC-2003: the progress log records the two-scenario Docker rerun and its result', () => {
  const progress = read('docs/progress.md')
  const line = progress.split('\n').find((row) => row.includes('AC-2003'))
  assert.ok(line !== undefined, 'docs/progress.md names the AC-2003 Docker rerun')
  assert.match(line, /B-01-H/)
  assert.match(line, /B-35-S/)
  assert.match(line, /\bpassed\b/)
})
