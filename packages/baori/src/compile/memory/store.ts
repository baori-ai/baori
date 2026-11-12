import { badName, badNumber } from '../../errors/memory/lines.js'
import { kebabCase } from '../../names.js'

const NAME = /^[a-z][a-z0-9-]*(\/[a-z][a-z0-9-]*)?$/

/** A memory or knowledge class as the compiler names it. */
export interface StoreClass {
  readonly name: string
  readonly packageName: string | undefined
}

/** The grant name of a class: kebab-case, with its package prefix, such as jira/customer-notes. */
export function storeName(cls: StoreClass): string {
  const own = kebabCase(cls.name)
  const name = cls.packageName === undefined ? own : `${cls.packageName}/${own}`
  if (!NAME.test(name) || name === 'conversation') throw badName(cls.name, name)
  return name
}

/** A whole number above 0, or undefined when the class leaves it out. */
export function wholeNumber(cls: string, property: string, value: unknown): number | undefined {
  if (value === undefined) return undefined
  if (typeof value === 'number' && Number.isInteger(value) && value > 0) return value
  throw badNumber(cls, property, value)
}

/** The kind pattern a subject follows, as the plan schema states it. */
export const kindPattern = NAME
