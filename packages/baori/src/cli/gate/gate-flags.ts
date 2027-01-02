import { strictly } from '../release/release-flags.js'

/** The flags of baori gate: none, so a stray word or flag is refused with the usage. */
export type GateFlags = Readonly<Record<string, never>>

/** How baori gate is run. */
/** The usage of baori gate, for its refusals and its help. */
export const gateUsage = 'baori gate'

/** Parses baori gate's flags strictly. */
export function gateFlagsOf(args: readonly string[]): GateFlags {
  strictly(args, {}, gateUsage)
  return {}
}
