import { checked } from './fixtures.js'
import type { Checked, Problem } from '../validate.js'
import type * as T from '../types.js'

export type { EnvironmentsDoc, Licence, EraseReceipt, DraftDescription } from '../types.js'

/** The Phase I contracts: the environments file (I23), the store agent licence (I34), the erase receipt and the draft. */

/** The DSSE payload type of a store agent licence (AF-D169). runtime/internal/dsse holds the same constant. */
export const LICENCE_PAYLOAD_TYPE = 'application/vnd.baori.licence.v1+json'

/** A licence lasts at most this many days from issued_at (AF-D148). Defined once; the check and the issuer read it. */
export const LICENCE_MAX_DAYS = 30

/** A licence is renewed this many days after issued_at (AF-D148). */
export const LICENCE_RENEW_DAYS = 7

const DAY_MS = 86_400_000

/** Checks an environments file (.baori/config/environments.json) as a writer. */
export function checkEnvironments(value: unknown): Checked<T.EnvironmentsDoc> {
  return checked<T.EnvironmentsDoc>('environments', 'writer', value)
}

/** Reads an environments file as a consumer. */
export function readEnvironments(value: unknown): Checked<T.EnvironmentsDoc> {
  return checked<T.EnvironmentsDoc>('environments', 'reader', value)
}

/** The problems of a licence's three times: expiry after issue and at most 30 days on, renewal at 7 days. */
function licenceTimeProblems(licence: T.Licence): Problem[] {
  const issued = Date.parse(licence.issued_at)
  const expires = Date.parse(licence.expires_at)
  const renew = Date.parse(licence.renew_after)
  const problems: Problem[] = []
  if (expires <= issued || expires - issued > LICENCE_MAX_DAYS * DAY_MS) {
    problems.push({
      path: '/expires_at',
      message: `must be after issued_at and at most ${String(LICENCE_MAX_DAYS)} days after it. Ask Eliyce for a new licence.`,
    })
  }
  if (renew <= issued || renew - issued > LICENCE_RENEW_DAYS * DAY_MS || renew > expires) {
    problems.push({
      path: '/renew_after',
      message: `must be after issued_at, at most ${String(LICENCE_RENEW_DAYS)} days after it and not after expires_at.`,
    })
  }
  return problems
}

/** Checks a store agent licence as a writer: the schema, then the 30-day and 7-day rules. */
export function checkLicence(value: unknown): Checked<T.Licence> {
  const result = checked<T.Licence>('licence', 'writer', value)
  if (!result.ok) return result
  const problems = licenceTimeProblems(result.value)
  return problems.length === 0 ? result : { ok: false, problems }
}

/** Reads a store agent licence as a consumer: the schema, then the same 30-day and 7-day rules, so it fails closed. */
export function readLicence(value: unknown): Checked<T.Licence> {
  const result = checked<T.Licence>('licence', 'reader', value)
  if (!result.ok) return result
  const problems = licenceTimeProblems(result.value)
  return problems.length === 0 ? result : { ok: false, problems }
}

/** Checks an erase receipt as a writer. */
export function checkEraseReceipt(value: unknown): Checked<T.EraseReceipt> {
  return checked<T.EraseReceipt>('erase-receipt', 'writer', value)
}

/** Reads an erase receipt as a consumer. */
export function readEraseReceipt(value: unknown): Checked<T.EraseReceipt> {
  return checked<T.EraseReceipt>('erase-receipt', 'reader', value)
}

/** Checks a draft description, the input of baori create, as a writer. */
export function checkDraft(value: unknown): Checked<T.DraftDescription> {
  return checked<T.DraftDescription>('draft', 'writer', value)
}

/** Reads a draft description as a consumer. */
export function readDraft(value: unknown): Checked<T.DraftDescription> {
  return checked<T.DraftDescription>('draft', 'reader', value)
}
