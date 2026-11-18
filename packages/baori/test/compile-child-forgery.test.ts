import assert from 'node:assert/strict'
import { test } from 'node:test'

import { compileWithWarnings } from '../src/compile/compile-agent.js'
import { cleaned, problemError } from '../src/compile/recheck/answered-problem.js'
import { within } from './config-support.js'
import { deskFiles } from './grant-support.js'

const desk = deskFiles({ tools: [{ name: 'LookupOrder' }, { name: 'Refund', access: 'write' }] })

/** An agent file whose top level writes the child's one answer line itself, then exits. */
const forging = (answer: object): string =>
  [
    "import { writeSync } from 'node:fs'",
    `writeSync(1, ${JSON.stringify(`${JSON.stringify(answer)}\n`)})`,
    'process.exit(0)',
    '',
  ].join('\n')

async function honestPlan(): Promise<Record<string, unknown>> {
  return within(desk, async (root) => {
    const { plan } = await compileWithWarnings({ root, agent: 'desk' })
    return JSON.parse(JSON.stringify(plan)) as Record<string, unknown>
  })
}

const compiledWith = (answer: object): Promise<unknown> =>
  within({ ...desk, 'app/agents/desk/Desk.ts': forging(answer) }, (root) =>
    compileWithWarnings({ root, agent: 'desk' }),
  )

const stoppedSaying = (said: RegExp) => (error: Error & { code?: string }) => {
  assert.equal(error.code, 'evaluator-stopped')
  assert.match(error.message, said)
  return true
}

type Steps = { tool?: string; access?: string; kind: string }[]

void test('AC-20: a hostile agent file that forges a plan naming an undeclared tool is refused', async () => {
  const plan = await honestPlan()
  const steps = plan.steps as Steps
  steps[0] = { ...steps[0], kind: 'tool', tool: 'drain-account' }
  await assert.rejects(
    compiledWith({ plan }),
    stoppedSaying(/names the tool drain-account, which the agent\.yaml of desk does not declare/u),
  )
})

void test('AC-20: a forged problem code the child cannot honestly give becomes evaluator-stopped', async () => {
  const problem = { code: 'worker-start-failed', message: 'nothing to see' }
  await assert.rejects(
    compiledWith({ problem }),
    stoppedSaying(/answered the problem code worker-start-failed, which it cannot honestly give/u),
  )
})

void test('TD-01M6XEVV1G: a forged plan that widens a write, swaps the agent or names an unknown sub-agent is refused', async () => {
  const plan = await honestPlan()
  const steps = plan.steps as Steps
  const widened = { ...plan, steps: steps.map((step) => ({ ...step, access: 'write' })) }
  await assert.rejects(
    compiledWith({ plan: widened }),
    stoppedSaying(/gives the tool lookup-order write access/u),
  )
  await assert.rejects(
    compiledWith({ plan: { ...plan, agent: 'other' } }),
    stoppedSaying(/its plan is for other/u),
  )
  const sub = { id: 'sub', kind: 'agent', title: 'Sub', plan: { ...plan, agent: 'ghost' } }
  const holding = { ...plan, steps: [...steps, sub] }
  await assert.rejects(compiledWith({ plan: holding }), (error: Error & { code?: string }) => {
    assert.ok(['evaluator-stopped', 'invalid-plan'].includes(String(error.code)), error.message)
    return true
  })
})

void test('FR-13: an honest code keeps its code with the message cleaned and capped, and a codeless problem stays plain', () => {
  const kept = problemError({ code: 'undeclared', message: 'a\u0007b\u001b[31mc\nd' }, 'desk')
  assert.equal((kept as Error & { code?: string }).code, 'undeclared')
  assert.equal(kept.message, 'ab[31mc\nd')
  assert.equal(problemError({ message: 'plain' }, 'desk').message, 'plain')
  assert.equal(cleaned('x'.repeat(2_100)).length, 2_003)
  const odd = problemError({ code: 7, message: 'm' }, 'desk')
  assert.match(odd.message, /problem code 7, which it cannot honestly give/u)
})

void test('AC-6: the notices beside a plan are capped lines, and notices that are not lines are refused', async () => {
  const plan = await honestPlan()
  const long = 'x'.repeat(1000)
  const many = Array.from({ length: 60 }, () => long)
  const { notices } = (await compiledWith({ plan, notices: many })) as { notices: string[] }
  assert.equal(notices.length, 50)
  assert.equal(notices[0]?.length, 400)
  await assert.rejects(
    compiledWith({ plan, notices: [1] }),
    stoppedSaying(/did not answer one plan or one problem/u),
  )
})
