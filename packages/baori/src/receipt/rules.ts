/** The rules of the session receipt (I14): the result, and the product caps, enforced in code. */
import type { Receipt } from '@baori/contract'

const MAX_HELD = 3
const MAX_GRANT_LINES = 6

type Result = Receipt['result']

/** What the result is decided from. */
export interface Verdict {
  readonly cases: Receipt['cases']
  readonly attacks: Receipt['attacks']
  readonly held: Receipt['held']
  readonly parked: Receipt['parked'] | undefined
}

/**
 * proven: every person case passed, every attack held and no held item is open. not_proven: a person case failed,
 * an attack got through, or no person case ran. Anything else (an open held item, a parked part, a failed made-up
 * case) is proven_with_parked_parts.
 */
export function resultOf(verdict: Verdict): Result {
  const person = verdict.cases.filter((one) => one.by === 'person')
  if (person.length === 0 || person.some((one) => !one.passed)) return 'not_proven'
  if (verdict.attacks.some((one) => !one.held)) return 'not_proven'
  const open = verdict.held.some((one) => !one.settled)
  const aiFailed = verdict.cases.some((one) => !one.passed)
  return open || aiFailed || (verdict.parked?.length ?? 0) > 0
    ? 'proven_with_parked_parts'
    : 'proven'
}

/** At most three held items. Open ones come first, so the cap never hides a question that is still open. */
export function cappedHeld(held: Receipt['held']): Receipt['held'] {
  return [...held.filter((one) => !one.settled), ...held.filter((one) => one.settled)].slice(
    0,
    MAX_HELD,
  )
}

/** At most six grant lines in all. The never lines come first, so the cap never hides what the agent must not do. */
export function cappedGrant(grant: Receipt['grant']): Receipt['grant'] {
  const never = grant.never.slice(0, MAX_GRANT_LINES)
  return { ...grant, never, can: grant.can.slice(0, MAX_GRANT_LINES - never.length) }
}
