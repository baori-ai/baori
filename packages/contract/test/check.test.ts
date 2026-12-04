import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  checkEvent,
  checkManifest,
  checkPlan,
  customEventNames,
  dataClasses,
  eventTypes,
  explain,
  riskLevels,
  schemas,
  walkPlan,
  type Plan,
  type WalkOptions,
} from '../src/index.js'

interface Def {
  enum?: string[]
  const?: string
  properties?: Record<string, Def>
  oneOf?: { $ref: string }[]
  $defs?: Record<string, Def>
}

interface Visited {
  path: string
  depth: number
}

const plan = (steps: unknown[]): Plan => {
  const result = checkPlan({ plan: 1, agent: 'demo', version: '1.0.0', steps })
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  return result.value
}

const code = (id: string, extra: Record<string, unknown> = {}): Record<string, unknown> => ({
  id,
  kind: 'code',
  ...extra,
})

const visited = (walked: Plan, options?: WalkOptions): Visited[] => {
  const seen: Visited[] = []
  const visit = (_step: unknown, path: string, depth: number): void => {
    seen.push({ path, depth })
  }
  if (options === undefined) walkPlan(walked, visit)
  else walkPlan(walked, visit, options)
  return seen
}

const assertSameSet = (actual: readonly string[], expected: readonly string[]): void => {
  assert.equal(new Set(actual).size, actual.length, 'the exported list has a duplicate')
  assert.deepEqual([...actual].sort(), [...expected].sort())
}

const defs = (schema: unknown): Record<string, Def> => (schema as Def).$defs ?? {}

const enumOf = (def: Def | undefined): string[] => {
  assert.ok(def?.enum, 'the schema definition has no enum')
  return def.enum
}

void test('customEventNames equals the CUSTOM name enum in the events schema', () => {
  const custom = defs(schemas.events).custom
  assertSameSet(customEventNames, enumOf(custom?.properties?.name))
  assert.equal(customEventNames.length, 48)
})

void test('eventTypes equals the event types the events schema accepts', () => {
  const events = defs(schemas.events)
  const refs = (schemas.events as Def).oneOf ?? []
  const types = refs.flatMap(({ $ref }) => {
    const type = events[$ref.replace('#/$defs/', '')]?.properties?.type
    return type?.const ?? type?.enum ?? []
  })
  assertSameSet(eventTypes, types)
})

void test('dataClasses equals the data class enum in the plan schema', () => {
  assertSameSet(dataClasses, enumOf(defs(schemas.plan).dataClass))
})

void test('riskLevels equals the risk enum in the plan schema', () => {
  assertSameSet(riskLevels, enumOf(defs(schemas.plan).risk))
})

void test('AC-15: a plan with a string module or none is accepted, any other module refused', () => {
  const base = { plan: 1, agent: 'demo', version: '1.0.0', steps: [code('only')] }
  assert.ok(checkPlan(base).ok)
  assert.ok(checkPlan({ ...base, module: 'support' }).ok)
  assert.equal(checkPlan({ ...base, module: 7 }).ok, false)
})

void test('checkManifest refuses a manifest without its required fields', () => {
  const result = checkManifest({ name: 'refund' })
  assert.equal(result.ok, false)
  assert.ok(result.problems.length > 0)
  for (const problem of result.problems) {
    assert.ok(problem.path.length > 0)
    assert.ok(problem.message.length > 0)
  }
})

// @obligation AC-501
void test('AC-501: an unknown key is refused by its name, and the other problems keep their Ajv sentence', () => {
  const result = checkManifest({ name: 'refund', colour: 'blue' })
  const messages = result.ok
    ? []
    : result.problems.map((problem) => `${problem.path} ${problem.message}`)
  assert.ok(messages.includes('/ must NOT have additional property colour'), messages.join('\n'))
  assert.ok(messages.every((message) => !message.includes('additional properties')))
  assert.ok(messages.some((message) => message.includes('must have required property')))
})

void test('checkEvent refuses an event with an unknown CUSTOM name', () => {
  const result = checkEvent({ type: 'CUSTOM', timestamp: 1, runId: 'r1', name: 'nope', value: {} })
  assert.equal(result.ok, false)
  assert.ok(result.problems.some((problem) => problem.path === '/name'))
})

void test('a problem with the whole document reports the path /', () => {
  const result = checkPlan('not a plan')
  assert.equal(result.ok, false)
  assert.ok(result.problems.some((problem) => problem.path === '/'))
})

void test('explain prints one line per problem', () => {
  const problems = [
    { path: '/', message: 'must be object' },
    { path: '/steps/0', message: 'must have required property kind' },
  ]
  assert.equal(explain(problems), '/ must be object\n/steps/0 must have required property kind')
})

void test('AC-7: walkPlan visits nested parallel, sequence and each steps with dotted paths', () => {
  const walked = plan([
    code('first'),
    { id: 'both', kind: 'parallel', steps: [code('a'), code('b')] },
    { id: 'inOrder', kind: 'sequence', steps: [code('c')] },
    { id: 'every', kind: 'each', reads: ['input.items'], steps: [code('d')] },
  ])
  assert.deepEqual(visited(walked), [
    { path: 'first', depth: 0 },
    { path: 'both', depth: 0 },
    { path: 'both.a', depth: 1 },
    { path: 'both.b', depth: 1 },
    { path: 'inOrder', depth: 0 },
    { path: 'inOrder.c', depth: 1 },
    { path: 'every', depth: 0 },
    { path: 'every.d', depth: 1 },
  ])
})

void test('AC-7: walkPlan descends into a sub-agent plan and an orUse fallback', () => {
  const inner = { plan: 1, agent: 'fraud', version: '1.0.0', steps: [code('history')] }
  const walked = plan([
    { id: 'fraud', kind: 'agent', agent: 'fraud', plan: inner },
    code('refund', { orUse: code('apology') }),
  ])
  assert.deepEqual(visited(walked), [
    { path: 'fraud', depth: 0 },
    { path: 'fraud.history', depth: 1 },
    { path: 'refund', depth: 0 },
    { path: 'refund.apology', depth: 1 },
  ])
})

void test('AC-7: walkPlan starts from the prefix and depth it is given', () => {
  const walked = plan([{ id: 'both', kind: 'parallel', steps: [code('a')] }])
  assert.deepEqual(visited(walked, { prefix: 'outer', depth: 2 }), [
    { path: 'outer.both', depth: 2 },
    { path: 'outer.both.a', depth: 3 },
  ])
})

void test('AC-7: walkPlan uses the defaults for an option that is left out', () => {
  const walked = plan([code('only')])
  assert.deepEqual(visited(walked, { prefix: 'outer' }), [{ path: 'outer.only', depth: 0 }])
  assert.deepEqual(visited(walked, { depth: 4 }), [{ path: 'only', depth: 4 }])
})

const asked = (check: unknown): boolean =>
  checkPlan({
    plan: 1,
    agent: 'demo',
    version: '1.0.0',
    steps: [
      {
        id: 'ask',
        kind: 'approval',
        approvers: ['lead'],
        via: { email: true },
        condition: { reads: ['order.total'], check },
      },
    ],
  }).ok

for (const op of ['>', '>=', '<', '<=', '===', '!==']) {
  void test(`AC-35: a check with the op ${op} is valid`, () => {
    assert.equal(asked({ read: 'order.total', op, value: 100 }), true)
  })
}

for (const value of ['open', true, false, null]) {
  void test(`a check may compare with ${JSON.stringify(value)}`, () => {
    assert.equal(asked({ read: 'order.total', op: '===', value }), true)
  })
}

const refused: readonly [string, unknown][] = [
  ['an unknown op', { read: 'order.total', op: '==', value: 100 }],
  ['no value', { read: 'order.total', op: '>' }],
  ['no read', { op: '>', value: 100 }],
  ['no op', { read: 'order.total', value: 100 }],
  ['an extra key', { read: 'order.total', op: '>', value: 100, also: 1 }],
  ['a value that is an object', { read: 'order.total', op: '>', value: {} }],
  ['a value that is a list', { read: 'order.total', op: '>', value: [] }],
]

for (const [name, check] of refused) {
  void test(`AC-35: a check with ${name} is refused`, () => {
    assert.equal(asked(check), false)
  })
}

const promised = (manifest?: unknown): boolean =>
  checkPlan({ plan: 1, agent: 'demo', version: '1.0.0', steps: [code('only')], manifest }).ok

const fullPromise = {
  job: 'Refund a delivered order.',
  owner: { team: 'support', person: 'sara@acme.example' },
  success: ['A clear request is refunded.'],
  never: ['Refund an order that is not delivered.'],
  riskDrivers: ['moves money'],
}

void test('AC-1: a full manifest, only a job, an owner with no team and no manifest are accepted', () => {
  assert.equal(promised(fullPromise), true)
  assert.equal(promised({ job: 'Refund a delivered order.' }), true)
  assert.equal(promised({ job: 'Refund.', owner: { person: 'sara@acme.example' } }), true)
  assert.equal(promised(), true)
})

const brokenPromises: readonly [string, unknown][] = [
  ['an unknown key', { ...fullPromise, users: ['support'] }],
  ['an owner with an unknown key', { ...fullPromise, owner: { team: 'support', desk: 'a' } }],
  ['an owner with alerts', { ...fullPromise, owner: { alerts: { slack: '#support' } } }],
  ['a success that is not a list', { ...fullPromise, success: 'x' }],
  ['a never with a number', { ...fullPromise, never: [7] }],
  ['riskDrivers that are not a list', { ...fullPromise, riskDrivers: 'moves money' }],
  ['no job', { owner: { team: 'support' } }],
]

for (const [name, manifest] of brokenPromises) {
  void test(`AC-2: a manifest with ${name} is refused`, () => {
    assert.equal(promised(manifest), false)
  })
}
