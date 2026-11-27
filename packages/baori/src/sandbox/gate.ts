import type { Io } from '../cli/io.js'
import type { SandboxSettingsWriter } from '../seams/ai-first.js'

/**
 * Stops a session before any work when the host sandbox cannot start (I6, INV-5). There is no unsandboxed
 * fallback and the message offers no way to run without it: it says what happened and the one next step.
 * Gives 0 when the session may start, 1 when it is refused.
 */
export async function sandboxGate(
  root: string,
  writer: SandboxSettingsWriter,
  io: Io,
): Promise<number> {
  const checked = await writer.check(root)
  if (checked.ok) return 0
  io.err(`Baori stopped before doing any work: the sandbox cannot start (${checked.code}).`)
  io.err(checked.next_step)
  return 1
}
