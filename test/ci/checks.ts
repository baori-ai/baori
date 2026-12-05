// Where every check guarantee now lives: the stages of scripts/checks/stages.mjs, which the pre-push hook, Paqad's
// checks stage and CI all run through scripts/checks.mjs, and the jobs of .github/workflows/checks.yml that run them.
// A CI job runs a check when one of its steps calls scripts/checks.mjs with --only that check, with --stage its
// stage, or with neither, and not only to print a plan; a step's ${{ matrix.<key> }} is read once for each value of
// the job's matrix.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import { parse } from 'yaml'

export interface Check {
  readonly name: string
  readonly run: string
  readonly area: string
  readonly needs?: string
  readonly env?: Readonly<Record<string, string>>
}

export interface Stage {
  readonly name: string
  readonly checks: readonly Check[]
}

export interface Step {
  readonly name?: string
  readonly uses?: string
  readonly run?: string
  readonly if?: string
  readonly with?: Readonly<Record<string, unknown>>
  readonly env?: Readonly<Record<string, string>>
  readonly 'timeout-minutes'?: number
  readonly 'working-directory'?: string
}

export interface Job {
  readonly needs?: string | readonly string[]
  readonly permissions?: Readonly<Record<string, string>>
  readonly if?: string
  readonly 'runs-on': string
  readonly 'timeout-minutes'?: number
  readonly services?: Readonly<Record<string, { image: string; env?: Record<string, string> }>>
  readonly env?: Readonly<Record<string, string>>
  readonly strategy?: {
    readonly 'fail-fast'?: boolean
    readonly matrix?: Readonly<
      Partial<Record<string, readonly string[]>> & {
        include?: readonly Readonly<Record<string, string>>[]
      }
    >
  }
  readonly steps: readonly Step[]
}

export interface Workflow {
  readonly on: Readonly<Record<string, unknown>>
  readonly permissions: Readonly<Record<string, string>>
  readonly jobs: Readonly<Record<string, Job>>
}

const CHECKS_YML = '.github/workflows/checks.yml'
export const RUN_CHECKS = 'node scripts/checks.mjs'

const root = join(import.meta.dirname, '../..')
const read = (path: string): string => readFileSync(join(root, path), 'utf8')

export const { STAGES } = (await import(
  new URL('../../scripts/checks/stages.mjs', import.meta.url).href
)) as {
  STAGES: readonly Stage[]
}
export const { areasOf } = (await import(
  new URL('../../scripts/checks/scope.mjs', import.meta.url).href
)) as {
  areasOf: (files: readonly string[]) => Set<string>
}

export const ciText = (): string => read(CHECKS_YML)
export const ci = (): Workflow => parse(ciText()) as Workflow

/** The job of checks.yml by its name, failing the test when there is none. */
export const ciJob = (name: string): Job => {
  const job = ci().jobs[name]
  assert.ok(job !== undefined, `checks.yml has no ${name} job`)
  return job
}

/** The check of stages.mjs by its name, failing the test when there is none. */
export const checkNamed = (name: string): Check => {
  const check = STAGES.flatMap((stage) => stage.checks).find((one) => one.name === name)
  assert.ok(check !== undefined, `stages.mjs has no ${name} check`)
  return check
}

const stageOf = (name: string): string =>
  STAGES.find((stage) => stage.checks.some((check) => check.name === name))?.name ?? ''

/** The values a matrix key takes, from its list or from each include entry, once each. */
export const matrixValues = (job: Job, key: string): string[] => {
  const matrix = job.strategy?.matrix
  const listed = key === 'include' ? [] : (matrix?.[key] ?? [])
  const included = (matrix?.include ?? []).flatMap((entry) => entry[key] ?? [])
  return [...new Set([...listed, ...included])]
}

/** Each command a job runs, with a matrix value read in for every value the matrix holds. */
export const jobRuns = (job: Job): string[] =>
  job.steps.flatMap((step) => {
    if (step.run === undefined) return []
    const key = /\$\{\{ matrix\.(\w+) \}\}/u.exec(step.run)?.[1]
    if (key === undefined) return [step.run]
    const values = matrixValues(job, key)
    return values.map((value) => step.run?.replaceAll(`\${{ matrix.${key} }}`, value) ?? '')
  })

const flagOf = (command: string, flag: string): string | undefined =>
  new RegExp(`${flag} (\\S+)`, 'u').exec(command)?.[1]

const selects = (command: string, check: string): boolean => {
  if (!command.startsWith(RUN_CHECKS) || /--(github-output|plan)\b/u.test(command)) return false
  const only = flagOf(command, '--only')
  const stage = flagOf(command, '--stage')
  if (only !== undefined) return only === check
  return stage === undefined || stage === stageOf(check)
}

/** The jobs of checks.yml that run the check. */
export const ciJobsRunning = (check: string): string[] =>
  Object.entries(ci().jobs)
    .filter(([, job]) => jobRuns(job).some((command) => selects(command, check)))
    .map(([name]) => name)

/** The commands the pre-push hook runs. */
export const prePushRuns = (): string[] => {
  const hooks = parse(read('lefthook.yml')) as { 'pre-push': { jobs: { run: string }[] } }
  return hooks['pre-push'].jobs.map((job) => job.run)
}

/** The command paqad's checks stage runs, from checks.yaml. */
export const paqadRuns = (): string[] => {
  const config = parse(read('.paqad/configs/feature-development/checks.yaml')) as {
    commands: { from_project_profile: readonly string[]; extra: Record<string, string> }
  }
  assert.deepEqual(config.commands.from_project_profile, [])
  return Object.values(config.commands.extra)
}

/** Asserts the command is a check that runs before each push, in Paqad's checks stage and in CI. */
export const runsBeforePushAndInCi = (command: string): Check => {
  const check = STAGES.flatMap((stage) => stage.checks).find((one) => one.run === command)
  assert.ok(check !== undefined, `no check of stages.mjs runs ${command}`)
  assert.ok(prePushRuns().includes(RUN_CHECKS), 'the pre-push hook does not run the checks')
  assert.deepEqual(paqadRuns(), [RUN_CHECKS], "paqad's checks stage does not run the checks")
  assert.ok(ciJobsRunning(check.name).length > 0, `no job of checks.yml runs ${check.name}`)
  return check
}
