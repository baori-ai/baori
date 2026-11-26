import { releaseFlagsOf, type ReleaseFlags } from '../release/release-flags.js'

export { strictly, text } from '../release/release-flags.js'

/** baori ship takes the flags of baori release, whose alias it is until it is removed. */
export function shipFlagsOf(args: readonly string[]): ReleaseFlags {
  return releaseFlagsOf(args)
}
