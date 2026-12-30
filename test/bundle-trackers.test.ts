// The trackers of the bundled Paqad change: the pin, the progress rows and the decisions entry that supersedes
// the earlier rulings by reference only.
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const repo = fileURLToPath(new URL('..', import.meta.url))
const read = (file: string): string => readFileSync(join(repo, file), 'utf8')
const CHANGE = '01M8RC1GWFH90XTEVERF3DAQ7Y'

const row = (text: string, start: string): string => {
  const found = text.split('\n').find((line) => line.startsWith(start))
  assert.ok(found !== undefined, `no row ${start}`)
  return found
}
const cell = (line: string, at: number): string => (line.split('|')[at] ?? '').trim()

/** This change's section of the decisions log. */
function entry(): string {
  const sections = read('docs/decisions-during-build.md').split('\n## ')
  const found = sections.find((one) => (one.split('\n')[0] ?? '').includes(CHANGE))
  assert.ok(found !== undefined, 'no decisions entry for this change')
  return found
}

// @obligation AC-30
void test('AC-30: the pin holds a version, an integrity and a fingerprint, and the pin note says the same', () => {
  const pin = JSON.parse(read('plugins/baori/paqad-pin.json')) as Record<string, string>
  assert.match(pin.version ?? '', /^\d+\.\d+\.\d+$/u)
  assert.match(pin.integrity ?? '', /^sha512-[A-Za-z0-9+/]{86}==$/u)
  assert.match(pin.fingerprint ?? '', /^sha256:[0-9a-f]{64}$/u)
  const note = read('plugins/baori/paqad-pin.md')
  assert.equal(
    row(note, '- Version: '),
    `- Version: \`${pin.version ?? ''}\` (the npm package \`paqad-ai\`).`,
  )
  for (const part of [pin.integrity ?? '', pin.fingerprint ?? '', 'never asks npm'])
    assert.ok(note.includes(part), part)
})

// @obligation AC-30
void test('AC-30: progress marks I11 and I30 built with the real-package proof and the chain that ran', () => {
  const progress = read('docs/progress.md')
  for (const id of ['I11', 'I30']) {
    const line = row(progress, `| ${id} `)
    assert.equal(cell(line, 4), 'Built', id)
    assert.ok(line.includes(CHANGE), id)
    assert.ok(line.includes('test/plugin-build-real-paqad.test.ts'), id)
  }
  assert.match(
    row(progress, '| I30 '),
    /The chain ran on Paqad's dispatch on 3 and 16 December 2026/u,
  )
  assert.match(cell(row(progress, '| "Paqad can be bundled"'), 4), /^Built by Paqad 1\.135\.0/u)
  assert.match(
    cell(row(progress, '| Paqad pinned inside the bundle'), 4),
    /^Built by Paqad 1\.135\.0/u,
  )
  assert.match(
    cell(row(progress, '| A Paqad release triggers'), 4),
    /^Built by Paqad: its release sends/u,
  )
})

// @obligation AC-30
void test('AC-30: the decisions entry supersedes the pin ruling and the earlier skill rule by reference, and no earlier line changes', () => {
  const text = entry()
  assert.ok(text.startsWith('2026-12-01'))
  for (const cite of [
    'D-01M8PZX5KBNZTWQTGM30DRT8NG',
    'D-01M8RCPX459MGDGRC3EX4VDQHK',
    'D-01M8RCPX3KWZGH7CR2M363T9AF',
    'AC-96 to AC-98',
    '"`plugins/build/assemble.mjs` is unchanged"',
    'TD-01M8REH1EYMWT96X8MCR7S3CG4',
  ])
    assert.ok(text.includes(cite), cite)
  assert.equal(text.split('by reference only').length - 1 >= 3, true)
  const diff = spawnSync(
    'git',
    ['diff', '--unified=0', 'HEAD', '--', 'docs/decisions-during-build.md'],
    {
      cwd: repo,
      encoding: 'utf8',
    },
  )
  assert.equal(diff.status, 0)
  const removed = diff.stdout.split('\n').filter((line) => /^-(?!--)/u.test(line))
  assert.deepEqual(removed, [])
})

/** What the tracker said before 30 December 2026 and is no longer true. */
const STALE = [
  /The first real publish is pending a person/u,
  /written but not run/u,
  /written, not run/u,
  /still the owner's task[^|]*rewrite/iu,
  /history rewrite of the public repository is still/u,
  /\(to create\)/u,
  /Not started: Paqad's release must send/u,
  /without which a real plugin build refuses/u,
  /must send the `paqad-release` dispatch/u,
  /has not filled `runtime-pin\.json`/u,
  /waits on Baori cutting rc\.3/u,
  /is cut from main after this change merges/u,
  /CHECK IN REPOSITORY for the rest/u,
  /Cut on `99cbc527`/u,
  /No plugin source\./u,
]

// @obligation AC-1
void test('AC-1: no stale row of the tracker remains, the runs of 15 to 17 December are recorded and O3 is still pending', () => {
  const progress = read('docs/progress.md')
  for (const stale of STALE) assert.doesNotMatch(progress, stale)
  for (const known of ['e34d677e', 'bf88f352', 'd5ac163d', '50010590520', '49908405900'])
    assert.ok(progress.includes(known), known)
  for (const day of ['15 December 2026', '16 December 2026', '17 December 2026'])
    assert.ok(progress.includes(`**${day}:**`), day)
  assert.match(row(read('docs/design/remaining-build.md'), '| O3 '), /Sandbox run on AWS: pending/u)
})

// @obligation AC-1
void test('AC-1: every acceptance number of 11.4 has a row that names a proof file in this repository', () => {
  const found = read('docs/progress.md')
    .split('\n## ')
    .find((one) => one.startsWith('Acceptance tests 11.4, number by number'))
  assert.ok(found !== undefined, 'no 11.4 evidence table')
  const numbers = [...Array.from({ length: 21 }, (_, at) => at + 1), 27, 28, 29, 30]
  for (const number of numbers) {
    const line = row(found, `| ${String(number)} `)
    const files = [...cell(line, 2).matchAll(/`([^`]+)`/gu)].map((one) => one[1] ?? '')
    assert.ok(files.length > 0, `11.4 number ${String(number)} names no proof`)
    for (const file of files) assert.ok(existsSync(join(repo, file)), file)
    assert.match(cell(line, 3), /^(Proved|In part: )/u, `11.4 number ${String(number)}`)
  }
})
