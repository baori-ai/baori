import { Entry } from '../flow/Entry.js'
import type { KeyOf, OutOf, StepClass } from '../flow/context.js'

/** One entry of a parallel group: step(LookupOrder). */
export function step<S extends StepClass>(cls: S): Entry<KeyOf<S>, OutOf<InstanceType<S>>> {
  return new Entry(cls)
}
