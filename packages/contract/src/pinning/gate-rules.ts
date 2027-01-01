import type { Problem } from '../validate.js'
import { isDateTime } from '../date-time.js'

/**
 * The rule of a gate request a JSON Schema cannot say, checked after the schema passes: both times are real and the
 * request lives at most 300 seconds. runtime/internal/contract holds the same rule.
 */

/** The refusal code of a gate request whose window is wrong or past. */
export const gateRequestExpired = 'gate-request-expired'

/** The longest a gate request may live, in seconds. */
export const gateRequestSeconds = 300

const millis = (value: unknown): number =>
  typeof value === 'string' && isDateTime(value) ? Date.parse(value) : Number.NaN

/** The problems of a gate request's window, for a request that already passed the writer schema. */
export function gateRequestProblems(request: unknown): Problem[] {
  const { issued_at, expires_at } = request as { issued_at?: unknown; expires_at?: unknown }
  const lives = millis(expires_at) - millis(issued_at)
  if (lives > 0 && lives <= gateRequestSeconds * 1000) return []
  return [
    {
      path: '/expires_at',
      message: 'must be after issued_at and at most 300 seconds later. Sign the request again.',
    },
  ]
}
