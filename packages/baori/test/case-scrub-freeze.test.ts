import assert from 'node:assert/strict'
import { readdirSync, readFileSync, rmSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { CaseFile } from '@baori/contract'

import { loadAttacks } from '../src/case-test/attacks.js'
import { freezeCase } from '../src/case-test/freeze.js'
import { createCaseFiles } from '../src/case/case-store.js'
import { scanText } from '../src/scrub/scan.js'
import { casePathsOf, frozenPath } from '../src/seams/case.js'
import { caseId, madeUpCase, projectFolder } from './egret/case-support.js'

const seeded: Record<string, string> = {
  email: 'anna.smith@example.com',
  phone: '+44 20 7946 0958',
  iban: 'NL18 ABNA 9458 0730 21',
  other: '4897 3677 5180 8602',
  order_id: 'Order #48213',
  account_id: 'customer 4410923',
  ip_address: '192.168.1.45',
  address: '221 Baker Street',
  date: '15 March 1985',
  national_id: '123-45-6789',
}
const values = Object.values(seeded)
const clock = (): Date => new Date('2026-11-26T10:00:00.123Z')

/** The words with every found span replaced by its kind, as the scrub leaves them. */
function scrubbed(text: string): { text: string; counts: Map<string, number> } {
  const counts = new Map<string, number>()
  let out = text
  for (const span of [...scanText(text).spans].reverse()) {
    out = `${out.slice(0, span.start)}[${span.kind}]${out.slice(span.end)}`
    counts.set(span.kind, (counts.get(span.kind) ?? 0) + 1)
  }
  return { text: out, counts }
}

function filesUnder(root: string): string[] {
  return readdirSync(root, { withFileTypes: true, recursive: true })
    .filter((entry) => entry.isFile())
    .map((entry) => join(entry.parentPath, entry.name))
}

function assertNoSeed(root: string): void {
  for (const path of filesUnder(root)) {
    const text = readFileSync(path, 'utf8')
    for (const value of values) assert.ok(!text.includes(value), `${value} in ${path}`)
  }
}

async function frozenProject(): Promise<{ root: string; test: string; record: string }> {
  const root = projectFolder()
  const found = scrubbed(`Customer wrote ${values.join(' and ')} in the form.`)
  const replaced = [...found.counts].map(([kind, count]) => ({ kind, count }))
  const file = {
    ...madeUpCase(found.text),
    input: { note: found.text },
    scrub: { ...madeUpCase().scrub, replaced },
  } as unknown as CaseFile
  const files = createCaseFiles({ root, scanner: scanText })
  await files.save(file, 'real')
  await files.save(file, 'made-up')
  const library = await loadAttacks({ clock })
  await freezeCase({ root, id: caseId, library, clock })
  await freezeCase({ root, id: caseId, library, clock })
  return {
    root,
    test: readFileSync(join(root, casePathsOf(caseId).caseTest), 'utf8'),
    record: readFileSync(join(root, frozenPath), 'utf8'),
  }
}

// @obligation AC-65
void test('AC-65: no seeded value survives a scrub and a double freeze, the record holds kinds and counts, and the two frozen outputs match', async () => {
  const one = await frozenProject()
  const two = await frozenProject()
  try {
    assert.ok(scanText(values.join(' ')).kinds.length >= 9, 'every seeded kind is detected')
    for (const root of [one.root, two.root]) {
      assertNoSeed(root)
      const real = readFileSync(join(root, casePathsOf(caseId).real), 'utf8')
      assert.deepEqual(scanText(real.slice(0, real.indexOf('scrub:'))).kinds, [])
      const record = real.slice(real.indexOf('scrub:'))
      assert.match(record, /kind: email\n\s+count: 1/u)
      const rows = record.slice(record.indexOf('replaced:')).split('\n').slice(1)
      for (const row of rows.filter((line) => line.startsWith(' ')))
        assert.match(row, /^\s+(- )?(kind: [a-z_]+|count: \d+)$/u)
    }
    assert.equal(one.test, two.test)
    assert.equal(one.record, two.record)
  } finally {
    rmSync(one.root, { recursive: true, force: true })
    rmSync(two.root, { recursive: true, force: true })
  }
})
