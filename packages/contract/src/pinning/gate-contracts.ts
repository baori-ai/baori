import { checked } from './fixtures.js'
import { gateRequestProblems } from './gate-rules.js'
import type { Checked } from '../validate.js'
import type * as T from '../types.js'

export type { GateRequest, GateUploadRequest, PinnedRuns, SlicePolicy } from '../types.js'
export { gateRequestExpired, gateRequestProblems, gateRequestSeconds } from './gate-rules.js'

/** The slice policy of the runtime image, and the signed operations of the gate. */

/** Checks a slice policy as a writer: every dial in its bounds and no other field. */
export function checkSlicePolicy(value: unknown): Checked<T.SlicePolicy> {
  return checked<T.SlicePolicy>('slice-policy', 'writer', value)
}

/** Reads a slice policy as a consumer; the guard itself holds the file to the writer's schema. */
export function readSlicePolicy(value: unknown): Checked<T.SlicePolicy> {
  return checked<T.SlicePolicy>('slice-policy', 'reader', value)
}

/** Checks a gate request as a writer: the schema, then its window of at most 300 seconds. */
export function checkGateRequest(value: unknown): Checked<T.GateRequest> {
  const result = checked<T.GateRequest>('gate-request', 'writer', value)
  if (!result.ok) return result
  const problems = gateRequestProblems(value)
  return problems.length === 0 ? result : { ok: false, problems }
}

/** Reads a gate request as a consumer; the gate itself holds a request to the writer's check. */
export function readGateRequest(value: unknown): Checked<T.GateRequest> {
  return checked<T.GateRequest>('gate-request', 'reader', value)
}

/** Checks the parts of a gate operation call the connector reads before the body, as a writer. */
export function checkGateUpload(value: unknown): Checked<T.GateUploadRequest> {
  return checked<T.GateUploadRequest>('gate-upload', 'writer', value)
}

/** Checks a pinned runs answer as a writer: counts and times for at most 100 releases. */
export function checkPinnedRuns(value: unknown): Checked<T.PinnedRuns> {
  return checked<T.PinnedRuns>('pinned-runs', 'writer', value)
}

/** Reads a pinned runs answer as a consumer. */
export function readPinnedRuns(value: unknown): Checked<T.PinnedRuns> {
  return checked<T.PinnedRuns>('pinned-runs', 'reader', value)
}
