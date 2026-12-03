// The trackers of the bundled Paqad change: the pin, the progress rows and the decisions entry that supersedes
// the earlier rulings by reference only.
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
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
void test('AC-30: progress marks I11 and I30 built with the real-package proof and the chain written but not run', () => {
  const progress = read('docs/progress.md')
  for (const id of ['I11', 'I30']) {
    const line = row(progress, `| ${id} `)
    assert.equal(cell(line, 4), 'Built', id)
    assert.ok(line.includes(CHANGE), id)
    assert.ok(line.includes('test/plugin-build-real-paqad.test.ts'), id)
  }
  assert.match(row(progress, '| I30 '), /written but not run \(CI is off\)/u)
  assert.match(cell(row(progress, '| "Paqad can be bundled"'), 4), /^Built by Paqad 1\.135\.0/u)
  assert.match(
    cell(row(progress, '| Paqad pinned inside the bundle'), 4),
    /^Built by Paqad 1\.135\.0/u,
  )
  assert.match(cell(row(progress, '| A Paqad release triggers'), 4), /^External: Paqad/u)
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
