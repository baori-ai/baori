import type { Memory as MemoryClass } from '../memory/Memory.js'
import type { Infer } from '../steps/types.js'
import { registerFake } from './registry.js'

type Known<T> = [T] extends [never] ? Record<string, unknown> : T

/** The fields of a memory's record, typed from its shape. */
type FieldsOf<C extends new () => MemoryClass> = Partial<Known<Infer<InstanceType<C>['shape']>>>

/**
 * Seeds a memory for the dev session and tests by its class: records by subject id. Unseeded means
 * empty, so a recall gives the shape's defaults. Nothing reaches a real store.
 */
export const Memory = {
  fake<C extends new () => MemoryClass>(
    cls: C,
    records: Readonly<Record<string, FieldsOf<C>>>,
  ): void {
    registerFake('memory', cls, { records })
  },
} as const
