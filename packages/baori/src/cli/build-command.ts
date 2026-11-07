import type { CompileWarning } from '../compile/unused.js'
import { buildProject, type BuiltAgent } from './build/build-project.js'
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

/** baori build: one line per agent, or the summary as one JSON object with --json. */
export async function buildCommand({ agent, json, target }: BuildFlags, io: Io): Promise<number> {
  const built = await buildProject(io.cwd, agent, target)
  if (json) io.out(JSON.stringify({ agents: built.agents, entryWarnings: built.entryWarnings }))
  else printBuilt(built.agents, io, built.entryWarnings)
  return 0
}
