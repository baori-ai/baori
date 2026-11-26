import { mkdtempSync, readdirSync, realpathSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { startWorker } from '../../worker/index.js'
import { buildProject } from '../build/build-project.js'
import type { GuardBuild } from '../guard-process.js'
import type { Io } from '../io.js'
import { anyFailed, deferredLines, reportLines, type ScaleReport } from './scale-checks.js'
import { runScale, type ScaleRun } from './scale-run.js'

/** The folder of a project's scale inputs: one scale/<agent>.json per agent with a loop. */
export const scaleFolder = 'scale'

/** The boundaries guard scale replaces: how the guard is built and how guard scale runs for one agent. */
export interface ScaleSeams {
  readonly buildGuard: (build: GuardBuild) => Promise<string>
  readonly runScale?: (run: ScaleRun) => Promise<ScaleReport>
}

/** The agents with a scale file in the project, by name. */
function scaleFiles(root: string): { agent: string; file: string }[] {
  let names: string[]
  try {
    names = readdirSync(join(root, scaleFolder))
  } catch {
    names = []
  }
  return names
    .filter((name) => name.endsWith('.json'))
    .sort()
    .map((name) => ({ agent: name.slice(0, -'.json'.length), file: join(root, scaleFolder, name) }))
}

/** Runs guard scale for each agent in turn and prints its lines as it comes. */
async function eachAgent(
  agents: readonly { agent: string; file: string }[],
  run: (agent: string, file: string) => Promise<ScaleReport>,
  io: Io,
): Promise<ScaleReport[]> {
  const reports: ScaleReport[] = []
  for (const { agent, file } of agents) {
    const report = await run(agent, file)
    reports.push(report)
    for (const line of reportLines(report)) io.out(line)
  }
  return reports
}

/**
 * baori test --scale: builds the project, then runs each agent of scale/<agent>.json on its fakes through guard
 * scale under the test-fast profile with tiny pages, in order, shuffled in lanes and killed at a checkpoint. It
 * prints a line per acceptance test and exits non-zero when any fails.
 */
export async function scaleMode(io: Io, seams: ScaleSeams): Promise<number> {
  const built = await buildProject(io.cwd)
  const root = built.project.root
  const agents = scaleFiles(root)
  if (agents.length === 0) {
    io.err(
      `baori test --scale found no ${scaleFolder}/<agent>.json: add one for each agent with a loop.`,
    )
    return 1
  }
  const scratch = realpathSync(mkdtempSync(join(tmpdir(), 'baori-test-')))
  try {
    io.out('Building the guard. The first build can take a minute.')
    const binary = await seams.buildGuard({ scratch })
    const worker = await startWorker({ root, plans: built.plans, port: 0 })
    let reports: ScaleReport[]
    try {
      reports = await eachAgent(
        agents,
        (agent, file) =>
          (seams.runScale ?? runScale)({ binary, root, worker: worker.url, agent, file }),
        io,
      )
    } finally {
      await worker.stop()
    }
    for (const line of deferredLines()) io.out(line)
    return anyFailed(reports) ? 1 : 0
  } finally {
    rmSync(scratch, { recursive: true, force: true })
  }
}
