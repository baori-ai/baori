import type { Memory as MemoryClass } from '../memory/Memory.js'
import type { Infer } from '../steps/types.js'
import { registerFake } from './registry.js'
import { about, fail, holds, reportsOf } from './reports.js'

type Known<T> = [T] extends [never] ? Record<string, unknown> : T

/** A memory class, with the package prefix its name may carry. */
type MemoryOf = (new () => MemoryClass) & { readonly packageName?: string | undefined }

/** The fields of a memory's record, typed from its shape. */
type FieldsOf<C extends MemoryOf> = Partial<Known<Infer<InstanceType<C>['shape']>>>

const shown = (fields: unknown): string => JSON.stringify(fields)

/**
 * Seeds a memory for the dev session and tests by its class, and checks what a run did with it.
 * Unseeded means empty, so a recall gives the shape's defaults. Nothing reaches a real store: a
 * remember in a fakes, replay or test run is a would remember, which the assertions read.
 */
export const Memory = {
  fake<C extends MemoryOf>(cls: C, records: Readonly<Record<string, FieldsOf<C>>>): void {
    registerFake('memory', cls, { records })
  },

  /** Passes when the memory was recalled, about the subject when one is given. */
  assertRecalled(cls: MemoryOf, subject?: string): void {
    if (reportsOf(cls, 'recall', subject).length === 0)
      fail(`${cls.name} was not recalled${about(subject)}.`)
  },

  /** Passes when the run would have remembered about the subject, with these field values when given. */
  assertRemembered<C extends MemoryOf>(cls: C, subject?: string, fields?: FieldsOf<C>): void {
    const written = reportsOf(cls, 'remember', subject)
    if (written.length === 0) fail(`${cls.name} remembered nothing${about(subject)}.`)
    if (fields === undefined || written.some((report) => holds(report, fields))) return
    const seen = written.map((report) => shown(report.fields)).join(', then ')
    fail(`${cls.name} did not remember ${shown(fields)}${about(subject)}; it remembered ${seen}.`)
  },

  /** Passes when the memory was forgotten about the subject. */
  assertForgotten(cls: MemoryOf, subject?: string): void {
    if (reportsOf(cls, 'forget', subject).length === 0)
      fail(`${cls.name} was not forgotten${about(subject)}.`)
  },

  /** Passes when the run would have remembered nothing in the memory. */
  assertNothingRemembered(cls: MemoryOf): void {
    const written = reportsOf(cls, 'remember')
    if (written.length === 0) return
    const subject = written[0]?.subject
    const where = typeof subject === 'string' ? about(subject) : ''
    fail(
      `${cls.name} was to remember nothing, and it remembered ${shown(written[0]?.fields)}${where}.`,
    )
  },
} as const
