/** The process entry of the scrub hook: reads the hook JSON from a stream, prints the outcome, returns the exit code. */
import type { Readable, Writable } from 'node:stream'

import { scrubHook } from './scrub-hook.js'
import type { HookSettings } from './scrub-hook.js'

/** Runs the hook over a stdin stream and writes the outcome to stdout. The plugin wiring calls this. */
export async function runScrubHook(
  stdin: Readable,
  stdout: Pick<Writable, 'write'>,
  settings: HookSettings = {},
): Promise<number> {
  const chunks: Buffer[] = []
  for await (const chunk of stdin) chunks.push(Buffer.from(chunk as Uint8Array))
  const outcome = scrubHook(Buffer.concat(chunks).toString('utf8'), settings)
  if (outcome.stdout !== '') stdout.write(outcome.stdout)
  return outcome.code
}
