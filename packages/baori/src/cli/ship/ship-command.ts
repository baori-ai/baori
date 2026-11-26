import { releaseCommand, type ReleaseCommandSeams } from '../release/release-command.js'
import type { ReleaseFlags } from '../release/release-flags.js'
import type { Io } from '../io.js'
import { baoriVersion } from '../make/connector-workflow.js'

/** The version after this minor one: baori ship is removed in it. */
export function nextMinor(version: string): string {
  const [major = '0', minor = '0'] = version.split('.')
  return `${major}.${String(Number(minor) + 1)}.0`
}

/** The one line baori ship prints before it runs baori release. */
export function shipPointer(): string {
  return `baori ship is now baori release and is removed in ${nextMinor(baoriVersion)}. Run baori release.`
}

/** baori ship, the alias of baori release for one minor version: one pointer line, then the same release. */
export async function shipCommand(
  flags: ReleaseFlags,
  io: Io,
  seams: ReleaseCommandSeams,
): Promise<number> {
  io.out(shipPointer())
  return releaseCommand(flags, io, seams)
}
