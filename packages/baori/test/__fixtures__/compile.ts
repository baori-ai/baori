import assert from 'node:assert/strict'
import { fileURLToPath } from 'node:url'

import type { Plan, Step } from '@baori/contract'

import { BuildError, compileAgent, type CatalogCode, type CompileOptions } from '../../src/index.js'

/** The folder of a fixture project. */
export const rootOf = (name: string): string =>
  fileURLToPath(new URL(`./${name}/`, import.meta.url))

/** Compiles a fixture agent from a flows module of the shop project. */
export function compile(
  module: string,
  exportName: string,
  extra: Partial<CompileOptions> = {},
): Promise<Plan> {
  return compileAgent({ root: rootOf('shop'), agent: 'shop', module, exportName, ...extra })
}

/** Asserts that compiling fails with the catalog entry, and returns the sentence. */
export async function refuses(run: Promise<unknown>, code: CatalogCode): Promise<string> {
  try {
    await run
  } catch (error) {
    assert.ok(error instanceof BuildError, 'the error is a BuildError')
    assert.equal(error.code, code, error.message)
    return error.message
  }
  return assert.fail(`compiling did not refuse with ${code}`)
}

export function kindOf<K extends Step['kind']>(
  plan: Plan,
  id: string,
  kind: K,
): Extract<Step, { kind: K }> {
  const found = plan.steps
    .flatMap((step) => (step.kind === 'parallel' ? step.steps : [step]))
    .find((step) => step.id === id)
  assert.equal(found?.kind, kind, `step ${id} is a ${kind} step`)
  return found as Extract<Step, { kind: K }>
}

export function stepsOf(list: readonly Step[]): Plan['steps'] {
  const [first, ...rest] = list
  assert.ok(first, 'the plan keeps at least one step')
  return [first, ...rest]
}

export const oneStep: Plan['steps'] = [{ id: 'only', kind: 'code' }]
