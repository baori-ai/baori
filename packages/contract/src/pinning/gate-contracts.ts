import { checked } from './fixtures.js'
import type { Checked } from '../validate.js'
import type * as T from '../types.js'

export type { SlicePolicy } from '../types.js'

/** The slice policy of the runtime image, and the signed operations of the gate. */

/** Checks a slice policy as a writer: every dial in its bounds and no other field. */
export function checkSlicePolicy(value: unknown): Checked<T.SlicePolicy> {
  return checked<T.SlicePolicy>('slice-policy', 'writer', value)
}

/** Reads a slice policy as a consumer; the guard itself holds the file to the writer's schema. */
export function readSlicePolicy(value: unknown): Checked<T.SlicePolicy> {
  return checked<T.SlicePolicy>('slice-policy', 'reader', value)
}
