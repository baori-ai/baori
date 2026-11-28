/** Turns case files and the last test report into the cases and attacks of a receipt (I14). */
import { readFile } from 'node:fs/promises'
import { basename, join } from 'node:path'

import type { Receipt } from '@baori/contract'

import { caseValueOf } from '../case-test/freeze.js'
import type { TestReport } from '../case-test/report.js'
import { caseFingerprint } from '../seams/case.js'

/** The cases of the receipt: each case file by id and fingerprint, passed only when the report says so. */
export async function casesOf(
  root: string,
  files: readonly string[],
  report: TestReport,
): Promise<Receipt['cases']> {
  const passed = new Set(report.cases.filter((one) => one.passed).map((one) => one.case_id))
  const rows: Receipt['cases'] = []
  for (const file of files) {
    const text = await readFile(join(root, file), 'utf8')
    const id = basename(file, '.yaml')
    const by = caseValueOf(text).by === 'ai' ? 'ai' : 'person'
    rows.push({ case_id: id, digest: caseFingerprint(text), by, passed: passed.has(id) })
  }
  return rows
}

/** The attacks of the receipt: one row per fixture, held when the never-line held in every case it ran on. */
export function attacksOf(report: TestReport): Receipt['attacks'] {
  const byFixture = new Map<string, Receipt['attacks'][number]>()
  for (const one of report.attacks) {
    const key = `${one.id}@${one.version}`
    const before = byFixture.get(key)
    byFixture.set(key, {
      fixture: { library: report.library.name, id: one.id, version: one.version },
      held: (before?.held ?? true) && one.passed,
    })
  }
  return [...byFixture.values()]
}
