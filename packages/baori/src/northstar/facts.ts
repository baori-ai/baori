/**
 * The facts of one release that the risk sentence and the trust card are made from (I29, FR-67, FR-68). They are
 * facts already on the customer's server: tests on real cases, who built and signed, what it can reach and cost per
 * run. Nothing here calls a model, so these features spend nothing against their ceiling.
 */

/** The facts of one release. */
export interface ReleaseFacts {
  readonly release: string
  /** The day the facts were true for, as YYYY-MM-DD. */
  readonly date: string
  readonly agent: string
  readonly tests: { readonly passed: number; readonly total: number }
  readonly reach: readonly string[]
  readonly cost_per_run_cents: number
  readonly builder: string
  readonly signers: readonly string[]
}

/** The flags of the I29 features in this cut; each is off unless set to "on". */
export const NORTHSTAR_FLAGS = {
  risk: 'BAORI_RISK_SENTENCE',
  card: 'BAORI_TRUST_CARD',
} as const

/** True only when the flag is set to "on". */
export function flagOn(env: (name: string) => string | undefined, flag: string): boolean {
  return env(flag) === 'on'
}

const text = (value: unknown): value is string => typeof value === 'string' && value.trim() !== ''
const count = (value: unknown): value is number => Number.isInteger(value) && (value as number) >= 0
const texts = (value: unknown): value is string[] => Array.isArray(value) && value.every(text)

function wrong(field: string): Error {
  return new Error(`The release facts have no valid ${field}. Fix the facts file and run again.`)
}

const day = (value: unknown): boolean => text(value) && /^\d{4}-\d{2}-\d{2}$/u.test(value)

const testsOk = (value: unknown): boolean => {
  const tests = (value ?? {}) as { passed?: unknown; total?: unknown }
  return count(tests.passed) && count(tests.total) && tests.passed <= tests.total
}

const CHECKS: readonly (readonly [keyof ReleaseFacts, (value: unknown) => boolean])[] = [
  ['release', text],
  ['date', day],
  ['agent', text],
  ['tests', testsOk],
  ['reach', texts],
  ['cost_per_run_cents', count],
  ['builder', text],
  ['signers', texts],
]

/** Checks parsed JSON is release facts, and says which field is wrong when it is not. */
export function readFacts(raw: unknown): ReleaseFacts {
  const facts = (raw ?? {}) as Record<string, unknown>
  const bad = CHECKS.find(([field, check]) => !check(facts[field]))
  if (bad !== undefined) throw wrong(bad[0])
  return facts as unknown as ReleaseFacts
}
