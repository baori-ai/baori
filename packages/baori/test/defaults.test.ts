import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Plan, Step } from '@baori/contract'

import { Agent, AiStep, Approval, CodeStep, Event, Notification, Tool } from '../src/index.js'
import { compile, refuses } from './__fixtures__/compile.js'

const stepOf = (plan: Plan, id: string): Step | undefined =>
  plan.steps
    .flatMap((step) => (step.kind === 'parallel' ? step.steps : [step]))
    .find((s) => s.id === id)

class LookupThing extends Tool {}
class SortThing extends AiStep {}
class CountThing extends CodeStep {}
class BigThing extends Approval {}
class ThingDone extends Notification {}
class ThingArrived extends Event {}
class Things extends Agent {}

void test('a tool that sets nothing is a read with its key and title from the class name', () => {
  const tool = new LookupThing()
  assert.equal(tool.key, 'lookupThing')
  assert.equal(tool.title, 'Lookup thing')
  assert.equal(tool.access, 'read')
  assert.deepEqual(
    [tool.input, tool.output, tool.service, tool.risk],
    [undefined, undefined, undefined, undefined],
  )
  assert.deepEqual([tool.secrets, tool.unique], [[], []])
  assert.deepEqual([tool.tries, tool.backoff, tool.timeout], [undefined, undefined, undefined])
  assert.equal(Reflect.get(tool, 'run'), undefined)
  assert.equal(Reflect.get(tool, 'reconcile'), undefined)
})

void test('an AI step that sets nothing leaves model, prompt and skill to agent.yaml', () => {
  const ai = new SortThing()
  assert.deepEqual([ai.key, ai.title], ['sortThing', 'Sort thing'])
  assert.deepEqual(
    [ai.input, ai.output, ai.model, ai.prompt, ai.skill],
    [undefined, undefined, undefined, undefined, undefined],
  )
})

void test('a code step that sets nothing has no output and no run', () => {
  const code = new CountThing()
  assert.deepEqual(
    [code.key, code.title, code.output, Reflect.get(code, 'run')],
    ['countThing', 'Count thing', undefined, undefined],
  )
})

void test('an approval that sets nothing has no approvers and leaves the rest unset', () => {
  const approval = new BigThing()
  assert.deepEqual(approval.approvers, [])
  assert.deepEqual(
    [approval.count, approval.via, approval.canChange, Reflect.get(approval, 'show')],
    [undefined, undefined, undefined, undefined],
  )
})

void test('a notification that sets nothing leaves its channels to agent.yaml', () => {
  const note = new ThingDone()
  assert.deepEqual(
    [note.key, note.via, note.dataClasses, Reflect.get(note, 'message')],
    ['thingDone', undefined, undefined, undefined],
  )
})

void test('an event that sets nothing has no source and no payload', () => {
  const event = new ThingArrived()
  assert.deepEqual(
    [event.key, event.title, event.source, event.payload],
    ['thingArrived', 'Thing arrived', undefined, undefined],
  )
})

void test('an agent that sets nothing has no schemas and an empty flow', () => {
  const agent = new Things()
  assert.deepEqual(
    [agent.key, agent.title, agent.input, agent.output],
    ['things', 'Things', undefined, undefined],
  )
  assert.deepEqual(agent.flow().record(), { nodes: [], output: undefined, onFailed: undefined })
})

void test('a read tool gets 3 tries, backoff 1 and 5, a 10s timeout (AC-8)', async () => {
  const order = stepOf(await compile('flows/happy.ts', 'Minimal'), 'order')
  assert.ok(order?.kind === 'tool')
  assert.equal(order.access, 'read')
  assert.deepEqual(order.retry, { tries: 3, backoff: [1, 5], timeout: '10s' })
  assert.deepEqual(order.hosts, ['api.shop.example', 'cdn.shop.example'])
})

void test('the class retry settings win over the framework defaults (AC-8)', async () => {
  const person = stepOf(await compile('flows/happy.ts', 'Happy'), 'person')
  assert.ok(person?.kind === 'tool')
  assert.deepEqual(person.retry, { tries: 4, backoff: [2], timeout: '3s' })
})

void test('agent.yaml narrows the hosts of the connection (AC-8)', async () => {
  const person = stepOf(await compile('flows/happy.ts', 'Happy'), 'person')
  assert.ok(person?.kind === 'tool')
  assert.deepEqual(person.hosts, ['api.shop.example'])
})

void test('a write tool gets no retry, and .tries on its line gives tries only', async () => {
  const plan = await compile('flows/happy.ts', 'Happy')
  const payment = stepOf(plan, 'payment')
  assert.ok(payment?.kind === 'tool')
  assert.deepEqual(payment.retry, { tries: 5 })
})

void test('an approval gets count 1 and stops with a sentence when its time runs out', async () => {
  const shown = stepOf(await compile('flows/happy.ts', 'Happy'), 'shown')
  assert.ok(shown?.kind === 'approval')
  assert.equal(shown.count, 1)
  assert.deepEqual(shown.otherwise, { action: 'stop', reason: 'no approval within 4 hours' })
})

void test('the flow line wins over agent.yaml for reminders (AC-8)', async () => {
  const shown = stepOf(await compile('flows/happy.ts', 'Happy'), 'shown')
  assert.ok(shown?.kind === 'approval')
  assert.equal(shown.remindAfter, '1h')
  assert.equal(shown.escalateAfter, '1d')
})

void test('the class wins over agent.yaml for approvers, count and channels', async () => {
  const lead = stepOf(await compile('flows/happy.ts', 'Happy'), 'lead')
  assert.ok(lead?.kind === 'approval')
  assert.deepEqual([lead.approvers, lead.count, lead.via], [['lead'], 3, { slack: '#leads' }])
})

void test('an AI step model comes from the class, then agent.yaml, then default', async () => {
  const happy = await compile('flows/happy.ts', 'Happy')
  const defaults = await compile('flows/happy.ts', 'Defaults')
  assert.equal(
    stepOf(happy, 'text')?.kind === 'ai' && stepOf(happy, 'text')?.model,
    'pinned:model-1',
  )
  assert.equal(stepOf(happy, 'kind')?.kind === 'ai' && stepOf(happy, 'kind')?.model, 'cheap')
  assert.equal(
    stepOf(defaults, 'guess')?.kind === 'ai' && stepOf(defaults, 'guess')?.model,
    'default',
  )
})

void test('a notification class channel wins over agent.yaml', async () => {
  const loud = stepOf(await compile('flows/happy.ts', 'Defaults'), 'loud')
  assert.ok(loud?.kind === 'notify')
  assert.deepEqual([loud.via, loud.dataClasses], [{ email: 'team@example.com' }, ['public']])
})

void test('the higher risk wins when the class says low and agent.yaml says high', async () => {
  const risky = stepOf(await compile('flows/rules.ts', 'risky'), 'risky')
  assert.ok(risky?.kind === 'tool')
  assert.equal(risky.risk, 'high')
})

const titles = (name: string): Promise<Plan> => compile('flows/titles.ts', name)
const groupTitle = async (name: string): Promise<string | undefined> =>
  (await titles(name)).steps.find((step) => step.kind === 'parallel')?.title

void test('AC-17: a lone wait with no .as takes the id wait', async () => {
  assert.equal(stepOf(await titles('Defaults'), 'wait')?.kind, 'wait')
})

void test('AC-17: a notification with no .as takes its class key as its id', async () => {
  assert.equal(stepOf(await titles('Defaults'), 'paid')?.kind, 'notify')
})

void test('AC-17: two waits with no .as refuse with a sentence naming the shared id', async () => {
  const message = await refuses(titles('TwoWaits'), 'two-waits')
  assert.equal(
    message,
    'Lines 2 and 3 of the TwoWaits flow both wait without a name, so both would get the id ' +
      "wait. Name each wait with .as('...') on its line.",
  )
})

void test('AC-18: a parallel group with no .title is titled the sentence case of its id', async () => {
  assert.equal(await groupTitle('Defaults'), 'Lookups')
})

void test('AC-18: a camelCase group id gives a title with its words apart', async () => {
  assert.equal(await groupTitle('GroupWords'), 'Look both')
})

void test('AC-18: .title on a parallel group overrides the derived title', async () => {
  assert.equal(await groupTitle('GroupTitled'), 'Look up the order')
})
