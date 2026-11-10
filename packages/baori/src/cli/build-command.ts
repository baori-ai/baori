import type { CompileWarning } from '../compile/unused.js'
import { buildProject, type BuiltAgent } from './build/build-project.js'
import type { BuildSeams } from './build/connectors.js'
import { buildGuard } from './guard-process.js'
import type { Io } from './io.js'
import type { BuildFlags } from './parse-flags.js'

const count = (number: number, noun: string): string =>
  `${String(number)} ${noun}${number === 1 ? '' : 's'}`

/** Each agent's line, then every warning with its file. */
export function printBuilt(
  agents: readonly BuiltAgent[],
  io: Io,
  entryWarnings: readonly CompileWarning[] = [],
): void {
  for (const { name, module, steps, warnings } of agents) {
    const where = module === null ? 'no module' : `module ${module}`
    io.out(`${name}: ${where}, ${count(steps, 'step')}, ${count(warnings.length, 'warning')}`)
  }
  for (const { file, message } of [
    ...agents.flatMap(({ warnings }) => warnings),
    ...entryWarnings,
  ]) {
    io.out(`warning: ${file}: ${message}`)
  }
}

/**
 * baori build: one line per agent, or the summary as one JSON object with --json. It is the one
 * command that asks the server of an mcp connection for its tool list, through the guard.
 */
export async function buildCommand(
  { agent, json, target }: BuildFlags,
  io: Io,
  seams: Pick<BuildSeams, 'buildGuard'> = { buildGuard },
): Promise<number> {
  const say = json ? io.err : io.out
  const built = await buildProject(io.cwd, agent, { ...seams, target, say, warn: io.err })
  if (json) io.out(JSON.stringify({ agents: built.agents, entryWarnings: built.entryWarnings }))
  else printBuilt(built.agents, io, built.entryWarnings)
  return 0
}
