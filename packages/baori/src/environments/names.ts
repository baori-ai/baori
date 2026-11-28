/**
 * The names of the environments file (I23): how a branch or tag becomes an environment name, and the names no route
 * may create. A {match} target takes the matched part of the branch in lower case, with every run of characters
 * other than letters and digits turned into one hyphen, so feature/Invoice_Bot becomes feature-invoice-bot. A name
 * longer than 63 characters is cut at 63 and loses any hyphen at its end.
 */
import type { SeamError } from '../seams/ai-first.js'

/** The names no branch route may create, so no branch can make a second production. */
const reservedNames: readonly string[] = ['production', 'prod', 'live']

/** The longest environment name, as the environments schema allows. */
const maxNameLength = 63

const namePattern = /^[a-z0-9][a-z0-9-]{0,62}$/u

/** A refusal of the environments file, with a stable code and the next step in plain words. */
export class EnvironmentsRefusal extends Error implements SeamError {
  override readonly name = 'EnvironmentsRefusal'
  readonly code: string
  readonly next_step: string

  constructor(code: string, sentence: string, nextStep: string) {
    super(`${sentence} ${nextStep}`)
    this.code = code
    this.next_step = nextStep
  }
}

/** The plain refusal object of a SeamError. */
export const refusalOf = (refusal: EnvironmentsRefusal): SeamError => ({
  code: refusal.code,
  next_step: refusal.next_step,
})

/** The environment name of a branch part: lower case, every other run of characters one hyphen, at most 63. */
export function environmentNameOf(part: string): string {
  const plain = part
    .toLowerCase()
    .replace(/[^a-z0-9]+/gu, '-')
    .replace(/^-+|-+$/gu, '')
  return plain.slice(0, maxNameLength).replace(/-+$/u, '')
}

/** True when a name is a valid environment name. */
export const isEnvironmentName = (name: string): boolean => namePattern.test(name)

/** True when a name is one no branch route may create. */
export const isReserved = (name: string): boolean => reservedNames.includes(name)

/** The part of a name a route pattern matches: after the prefix for a trailing *, the whole name otherwise. */
export function matchOf(pattern: string, name: string): string | undefined {
  if (!pattern.endsWith('*')) return pattern === name ? name : undefined
  const prefix = pattern.slice(0, -1)
  return name.startsWith(prefix) ? name.slice(prefix.length) : undefined
}

/** True when a route target is a template that takes the matched part. */
export const isTemplate = (to: string): boolean => to.includes('{match}')

/** The environment name a route target gives for a matched part. */
export function targetOf(to: string, match: string): string {
  if (!isTemplate(to)) return to
  return environmentNameOf(to.replace('{match}', match))
}

/** True when a name fits a route target, a fixed name or a {match} template. */
export function fitsTarget(to: string, name: string): boolean {
  if (!isTemplate(to)) return to === name
  const [before = '', after = ''] = to.split('{match}')
  return (
    name.length > before.length + after.length && name.startsWith(before) && name.endsWith(after)
  )
}
