import assert from 'node:assert/strict'
import { test } from 'node:test'

import { compile, kindOf, refuses } from './__fixtures__/compile.js'

const research = (name: string) => compile('flows/loops/research.ts', name)

void test('AC-23: a .research line builds a research step with its split, branch and join and its caps', async () => {
  const plan = await research('looked')
  const step = kindOf(plan, 'looked', 'research')
  assert.equal(step.title, 'Research note')
  assert.deepEqual(step.reads, ['input.note'])
  assert.deepEqual([step.rounds, step.branches, step.branchWithin], [2, 6, '30s'])
  assert.deepEqual(
    step.steps.map((inner) => [inner.id, inner.kind]),
    [
      ['parts', 'code'],
      ['part', 'code'],
      ['joined', 'code'],
    ],
  )
})

void test('AC-23: a research line with a cap below one stops the build with research-bad-caps', async () => {
  const message = await refuses(research('badCaps'), 'research-bad-caps')
  assert.match(
    message,
    /The research line looked .* has caps it cannot keep\. Give rounds and branches/,
  )
})

void test('AC-23: a research question that is not one path, or a step keyed like a name it keeps, stops the build', async () => {
  const computed = await refuses(research('computed'), 'loop-list-not-list')
  assert.match(computed, /its question mapping does not name one value in the context/)
  const kept = await refuses(research('kept'), 'loop-key-clash')
  assert.match(kept, /which the research step looked keeps for its own steps/)
})
