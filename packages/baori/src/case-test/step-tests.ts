/**
 * The step test results of the last baori test, kept at .baori/step-tests.json (git-ignored) in the shape the dev
 * guard serves to the living view (GET /api/step-tests): one row per plan step with the tests that passed and failed.
 * A case test runs an agent, so every step of that agent's compiled plan carries the agent's case and attack counts.
 * A step no test ran on carries 0 and 0, and the view draws it draft.
 */
import { readFile } from 'node:fs/promises'
import { join } from 'node:path'

import { walkPlan, type Plan } from '@baori/contract'

import { plansFolder } from '../cli/build/plans-folder.js'
import { camelCase, pascalCase } from '../names.js'
import type { TestReport } from './report.js'
import { keepJson } from './saved-report.js'

/** The tests of one step, as the guard serves them. */
export interface StepTestRow {
  readonly step: string
  readonly passed: number
  readonly failed: number
}

export const stepTestsPath: string = join('.baori', 'step-tests.json')

/** Every step path of a compiled plan, top to bottom. */
const pathsOf = (plan: Plan): string[] => {
  const paths: string[] = []
  walkPlan(plan, (_step, path) => paths.push(path))
  return paths
}

/** The compiled plan of an agent, or undefined when it is not built or not readable. */
async function planOf(root: string, agent: string): Promise<Plan | undefined> {
  try {
    const value = JSON.parse(await readFile(join(root, plansFolder, `${agent}.json`), 'utf8')) as {
      steps?: unknown
    }
    return Array.isArray(value.steps) ? (value as Plan) : undefined
  } catch {
    return undefined
  }
}

/** The step rows of a test run: each step of each tested agent's plan, with that agent's tests. */
export async function stepRowsOf(root: string, report: TestReport): Promise<StepTestRow[]> {
  const agentOf = new Map(report.cases.map((one) => [one.case_id, one.agent]))
  const rows = new Map<string, { passed: number; failed: number }>()
  for (const agent of new Set(agentOf.values())) {
    const plan = await planOf(root, agent)
    const ran = [
      ...report.cases.filter((one) => one.agent === agent),
      ...report.attacks.filter((one) => agentOf.get(one.case_id) === agent),
    ]
    const passed = ran.filter((one) => one.passed).length
    for (const path of plan === undefined ? [] : pathsOf(plan)) {
      const before = rows.get(path) ?? { passed: 0, failed: 0 }
      rows.set(path, {
        passed: before.passed + passed,
        failed: before.failed + ran.length - passed,
      })
    }
  }
  return [...rows].map(([step, count]) => ({ step, ...count }))
}

/** Keeps the step rows, replacing the file before. */
export const saveStepTests = (root: string, rows: readonly StepTestRow[]): Promise<void> =>
  keepJson(root, stepTestsPath, { results: rows })

/** The file baori create writes first: every drafted step not built, so the view reads 0 of N. Rows carry the plan's step keys (the camelCase of the class name). */
export const draftedStepTests = (ids: readonly string[]): { results: StepTestRow[] } => ({
  results: ids.map((id) => ({ step: camelCase(pascalCase(id)), passed: 0, failed: 0 })),
})
