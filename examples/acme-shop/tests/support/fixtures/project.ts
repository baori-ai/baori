import assert from 'node:assert/strict'
import { fileURLToPath } from 'node:url'

import type { Plan } from '@baori/contract'
import { BuildError, compileAgent, type CompileOptions } from 'baori'

const root = fileURLToPath(new URL('../../..', import.meta.url))

/** Compiles an Acme Shop agent, from its own class file or from a test fixture export. */
export function compileShop(agent: string, extra: Partial<CompileOptions> = {}): Promise<Plan> {
  return compileAgent({ root, agent, ...extra })
}

/** The BuildError a compile stops with; fails the test when it returns a plan. */
export async function refusal(run: Promise<unknown>): Promise<BuildError> {
  try {
    await run
  } catch (error) {
    assert.ok(error instanceof BuildError)
    return error
  }
  return assert.fail('the compile returned a plan')
}

/** The lines where two texts differ, for a readable failure. */
export function lineDiff(want: string, got: string): string {
  const wanted = want.split('\n')
  const gotten = got.split('\n')
  const lines: string[] = []
  for (let index = 0; index < Math.max(wanted.length, gotten.length); index += 1) {
    if (wanted[index] === gotten[index]) continue
    const before = wanted[index] ?? '(none)'
    lines.push(`line ${String(index + 1)}: want ${before}, got ${gotten[index] ?? '(none)'}`)
  }
  return lines.slice(0, 20).join('\n')
}
