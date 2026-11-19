import { execFile } from 'node:child_process'
import { join } from 'node:path'

import { plansFolder } from '../build/plans-folder.js'
import { reportOf, type ScaleReport } from './scale-checks.js'

/** The page size the scale test reads under: tiny, so a small source passes many pages. */
export const scalePageSize = 2

/** What runs guard scale for one agent: the binary, the project, the worker and the agent's scale file. */
export interface ScaleRun {
  readonly binary: string
  readonly root: string
  readonly worker: string
  readonly agent: string
  readonly file: string
}

/** The arguments of guard scale for one agent, in fakes mode with tiny pages. */
export function scaleArgs(run: ScaleRun): string[] {
  return [
    'scale',
    `--plans=${join(run.root, plansFolder)}`,
    `--worker=${run.worker}`,
    '--mode=fakes',
    `--agent=${run.agent}`,
    `--input=${run.file}`,
    `--page-size=${String(scalePageSize)}`,
  ]
}

/** Runs guard scale for one agent in the project and reads its report. */
export function runScale(run: ScaleRun): Promise<ScaleReport> {
  return new Promise((resolve) => {
    execFile(
      run.binary,
      scaleArgs(run),
      { cwd: run.root, maxBuffer: 16 * 1024 * 1024 },
      (error, stdout, stderr) => {
        resolve(reportOf(run.agent, error === null ? stdout : `${stdout}${stderr}`))
      },
    )
  })
}
