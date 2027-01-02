import { join } from 'node:path'

import { evalFolderOf } from '../../case-test/evals/eval-cases.js'
import { badFlag } from '../../errors/cli.js'
import { evalUnknownAgent } from '../../errors/make/evals.js'
import { loadProject } from '../../project/load-project.js'
import type { Io } from '../io.js'
import { filled, type Stub } from './project/stubs.js'
import { requireProject, writeNew } from './project/write-new.js'

/** The usage of baori make:eval, for its refusals and its help. */
export const usage = 'baori make:eval <agent>'

/** The first eval case make:eval writes, in the form of a case file without its stamps. */
export const evalStub: Stub = {
  name: 'eval-case.yaml',
  text: `# One case the agent must get right every time. Copy this file for each further case; ten are a good start.
# Use made-up names, addresses and numbers only: this file is committed.
agent: {{agent}}
summary: Say in one sentence what this case is about.
# What the agent receives, in the shape of its input.
input: {}
expected:
  outcome: Say what must happen.
  # pauses_for_person: true   when the run must stop for a person's decision
  # refused: true             when the agent must refuse
`,
}

/** baori make:eval: writes the case folder of an agent with its first case. */
export async function makeEvalCommand(args: readonly string[], io: Io): Promise<number> {
  const [agent = '', ...more] = args
  if (agent === '' || agent.startsWith('-') || more.length > 0)
    throw badFlag('baori make:eval takes the name of one agent', usage)
  requireProject(io.cwd, 'make:eval')
  const project = await loadProject(io.cwd)
  if (!project.agents.includes(agent)) throw evalUnknownAgent(agent, project.agents)
  const manifest = project.manifest(agent)
  const folder = evalFolderOf(agent, manifest)
  const file = join(folder, 'first-case.yaml')
  const text = filled(io.cwd, evalStub, { agent })
  writeNew(io.cwd, { command: 'make:eval', files: { [file]: text } })
  io.out(`Wrote ${file}`)
  if (manifest.evals?.cases === undefined) {
    io.out('Name the folder in agent.yaml:')
    io.out(`  evals: { cases: ${folder} }`)
  }
  io.out(`Next: fill in the case, then npx baori test --evals --agent ${agent}`)
  return 0
}
