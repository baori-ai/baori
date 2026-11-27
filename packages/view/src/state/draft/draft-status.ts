/**
 * The draft view (I9): which steps are still draft and which are built and tested. Decided by code from the
 * compiled plan and the test results, at zero tokens. A step is solid when it is in the compiled plan (so its class
 * exists and compiles) and its tests ran and passed. Choice recorded for the integration step: draft is derived from
 * plan plus results, not read from the optional `draft` flag W0 put on picture.json, because that flag sits on the
 * Brain's things and the plan has no draft field.
 */
import type { Plan, Step } from '@baori/contract'

import { grouped, joined } from '../../diagram/plan-steps.js'

/** The tests of one step, as the last test run reported them. */
export interface StepTestResult {
  readonly step: string
  readonly passed: number
  readonly failed: number
}

/** The two words a step carries. The words carry the meaning, never the line style alone. */
type DraftWord = 'draft' | 'built and tested'

/** Where one step stands, with a sentence that says why in plain words. */
interface StepDraft {
  readonly path: string
  readonly draft: boolean
  readonly word: DraftWord
  readonly why: string
  /** What a screen reader reads for the box. */
  readonly speech: string
}

/** The whole draft view. */
export interface DraftView {
  readonly steps: Readonly<Record<string, StepDraft>>
  readonly total: number
  readonly built: number
  /** For example "3 of 7 steps built and tested". */
  readonly header: string
}

const flatten = (steps: readonly Step[], prefix: string): string[] =>
  steps.flatMap((step) => {
    const own = joined(prefix, step.id)
    return [own, ...flatten(grouped(step) ?? [], own)]
  })

const reasonOf = (result: StepTestResult | undefined): string | undefined => {
  if (result === undefined) return 'It stays draft: no test has run on this step yet.'
  if (result.failed > 0) {
    const tests = result.failed === 1 ? '1 test fails' : `${String(result.failed)} tests fail`
    return `It stays draft: ${tests}. Fix the step, then run the tests again.`
  }
  if (result.passed === 0) return 'It stays draft: this step has no passing test yet.'
  return undefined
}

const stepOf = (path: string, result: StepTestResult | undefined): StepDraft => {
  const why = reasonOf(result)
  if (why === undefined)
    return {
      path,
      draft: false,
      word: 'built and tested',
      why: 'Built and tested.',
      speech: `${path}, built and tested`,
    }
  return { path, draft: true, word: 'draft', why, speech: `${path}, draft. ${why}` }
}

/** The draft view of a compiled plan and the last test results. A step no result names has had no test run. */
export function draftView(plan: Plan, results: readonly StepTestResult[]): DraftView {
  const byStep = new Map(results.map((one) => [one.step, one]))
  const entries = flatten(plan.steps, '').map(
    (path) => [path, stepOf(path, byStep.get(path))] as const,
  )
  const built = entries.filter(([, one]) => !one.draft).length
  return {
    steps: Object.fromEntries(entries),
    total: entries.length,
    built,
    header: `${String(built)} of ${String(entries.length)} steps built and tested`,
  }
}

/** The paths of the steps that are still draft: what the line styles ask. */
export const draftPaths = (view: DraftView): ReadonlySet<string> =>
  new Set(
    Object.values(view.steps)
      .filter((one) => one.draft)
      .map((one) => one.path),
  )
