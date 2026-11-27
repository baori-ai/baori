/**
 * The report of the last baori test, kept at .baori/test-report.json (git-ignored) so baori receipt reads the same
 * report the person saw, never a fresh run.
 */
import { mkdir, readFile, rename, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'

import type { TestReport } from './report.js'

export const savedReportPath: string = join('.baori', 'test-report.json')

/** Keeps the report, replacing the one before. */
export async function saveReport(root: string, report: TestReport): Promise<void> {
  const file = join(root, savedReportPath)
  await mkdir(dirname(file), { recursive: true })
  const temp = `${file}.${String(process.pid)}.tmp`
  await writeFile(temp, `${JSON.stringify(report, null, 2)}\n`, { mode: 0o600 })
  await rename(temp, file)
}

const isReport = (value: unknown): value is TestReport => {
  const one = value as Partial<TestReport> | null
  return (
    typeof one === 'object' &&
    one !== null &&
    Array.isArray(one.cases) &&
    Array.isArray(one.attacks) &&
    typeof one.passed === 'boolean' &&
    typeof one.library === 'object'
  )
}

/** The report of the last baori test, or null when none was kept or the file is not a report. */
export async function savedReport(root: string): Promise<TestReport | null> {
  try {
    const value = JSON.parse(await readFile(join(root, savedReportPath), 'utf8')) as unknown
    return isReport(value) ? value : null
  } catch {
    return null
  }
}
