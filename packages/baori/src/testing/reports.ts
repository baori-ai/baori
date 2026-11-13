import { AssertionError } from 'node:assert'
import { isDeepStrictEqual } from 'node:util'

import { storeName } from '../compile/memory/store.js'

/** What a memory or search line did in a fakes, replay or test run, as the guard told the worker. */
export interface Report {
  readonly kind: 'memory' | 'knowledge'
  readonly name: string
  readonly verb: string
  readonly subject: unknown
  readonly fields: Readonly<Record<string, unknown>>
  readonly question: unknown
}

/** A memory or knowledge class as an assertion names it. */
export interface Kept {
  readonly name: string
  readonly packageName?: string | undefined
}

const reports: Report[] = []

const isObject = (value: unknown): value is Readonly<Record<string, unknown>> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

/** Records a report the guard sent the worker. A body that names no memory or set and no verb is let go. */
export function recordReport(body: Readonly<Record<string, unknown>>): void {
  const { memory, set, verb, subject, fields, question } = body
  if (typeof verb !== 'string') return
  const named = typeof memory === 'string' ? memory : set
  if (typeof named !== 'string') return
  reports.push({
    kind: typeof memory === 'string' ? 'memory' : 'knowledge',
    name: named,
    verb,
    subject,
    fields: isObject(fields) ? fields : {},
    question,
  })
}

/** Forgets every report, between tests. */
export function clearReports(): void {
  reports.length = 0
}

/** The reports of one class and verb, about one subject when one is given. */
export function reportsOf(cls: Kept, verb: string, subject?: string): readonly Report[] {
  const name = storeName({ name: cls.name, packageName: cls.packageName })
  return reports.filter(
    (report) =>
      report.name === name &&
      report.verb === verb &&
      (subject === undefined || report.subject === subject),
  )
}

/** Whether a report wrote or found every field given, with the value given. */
export const holds = (report: Report, fields: Readonly<Record<string, unknown>>): boolean =>
  Object.entries(fields).every(([name, value]) => isDeepStrictEqual(report.fields[name], value))

/** Fails a test with a sentence. */
export function fail(sentence: string): never {
  throw new AssertionError({ message: sentence })
}

/** How a subject reads in a sentence: about c-42, or nothing for a memory with no subject. */
export const about = (subject: string | undefined): string =>
  subject === undefined ? '' : ` about ${subject}`
