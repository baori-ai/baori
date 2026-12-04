import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { Plan } from '@baori/contract'
import { compileAgent } from 'baori'

import { composeBrief } from '../app/brain/brief.ts'
import { CountBatch, countBatch } from '../app/brain/steps/CountBatch.ts'
import { Summarise, found } from '../app/brain/steps/Summarise.ts'
import { brainSchedules, brainTools, moduleName, offeredTo, scheduleBrain } from '../src/index.ts'
import {
  agents,
  connections,
  configOfThePilot,
  copyOfThePilot,
  manifestOf,
  toolTable,
  type AgentName,
} from './support.ts'

const writes = (): string[] =>
  Object.entries(brainTools())
    .filter(([, tool]) => tool.access === 'write')
    .map(([name]) => name)

const granted = (agent: AgentName): [string, string][] =>
  Object.entries(manifestOf(agent).tools ?? {})

// @obligation AC-103
void test('AC: the Brain agents are read only (AC-103): only intake holds a write tool, picture-file', () => {
  assert.deepEqual(writes(), ['baori/picture-file'])
  assert.deepEqual(offeredTo['baori/picture-file'], ['intake'])
  assert.deepEqual(offeredTo['baori/picture-take'], ['intake'])
  const writers = agents.filter((agent) => granted(agent).some(([, access]) => access === 'write'))
  assert.deepEqual(writers, ['intake'])
  assert.deepEqual(manifestOf('intake').connections, ['baori:read', 'baori:write'])
  assert.deepEqual(manifestOf('watch').connections, ['baori:read'])
  assert.deepEqual(manifestOf('brief').connections, ['baori:read'])
  for (const agent of agents) {
    for (const [tool, access] of granted(agent)) {
      assert.ok(tool.startsWith('baori/'), `${agent} reaches only the built-in baori connection`)
      assert.equal(brainTools()[tool]?.access, access, `${tool} is granted at its own access`)
      assert.equal(offeredTo[tool]?.includes(agent), true, `${tool} is offered to ${agent}`)
    }
  }
})

// @obligation AC-103
void test('AC-103: intake runs every 15 minutes, watch daily and brief weekly', () => {
  const calls: string[] = []
  const verbs = {
    everyMinutes: (n: number) => (calls.push(`every ${String(n)} minutes`), verbs),
    daily: () => (calls.push('daily'), verbs),
    mondays: () => (calls.push('mondays'), verbs),
    at: (hour: number) => (calls.push(`at ${String(hour)}`), verbs),
    in: (zone: string) => (calls.push(`in ${zone}`), verbs),
  }
  const entry = {
    schedule: (agent: { name?: string }) => (calls.push(`schedule ${agent.name ?? ''}`), verbs),
  }
  class Intake {
    readonly runs = 'every 15 minutes'
  }
  class Watch {
    readonly runs = 'daily'
  }
  class Brief {
    readonly runs = 'weekly'
  }
  scheduleBrain(entry, { intake: Intake, watch: Watch, brief: Brief }, 'Europe/Amsterdam')
  assert.deepEqual(calls, [
    'schedule Intake',
    'every 15 minutes',
    'schedule Watch',
    'daily',
    `at ${String(brainSchedules.watch.hour)}`,
    'in Europe/Amsterdam',
    'schedule Brief',
    'mondays',
    `at ${String(brainSchedules.brief.hour)}`,
    'in Europe/Amsterdam',
  ])
  calls.length = 0
  scheduleBrain(entry, { intake: Intake, watch: Watch, brief: Brief })
  assert.ok(!calls.some((call) => call.startsWith('in ')), 'no zone given, so none is set')
  assert.equal(moduleName, '@baori/brain')
})

const plansOf = async (): Promise<Record<AgentName, Plan>> => {
  const pilot = copyOfThePilot()
  try {
    const plans = {} as Record<AgentName, Plan>
    for (const agent of agents) {
      plans[agent] = await compileAgent({
        root: pilot.root,
        agent,
        connections,
        config: configOfThePilot,
        tools: toolTable(),
      })
    }
    return plans
  } finally {
    pilot.drop()
  }
}

interface Seen {
  readonly tool?: string
  readonly access?: string
  readonly kind: string
  readonly steps?: readonly Seen[]
}

const toolSteps = (plan: Plan): Seen[] =>
  (plan.steps as readonly Seen[]).flatMap((step) => [step, ...(step.steps ?? [])])

// @obligation AC-107
void test('AC: the pilot builds read only (AC-107): intake, watch and brief compile and only intake writes', async () => {
  const plans = await plansOf()
  const writing = agents.filter((agent) =>
    toolSteps(plans[agent]).some((step) => step.kind === 'tool' && step.access === 'write'),
  )
  assert.deepEqual(writing, ['intake'])
  const used = (agent: AgentName): string[] =>
    toolSteps(plans[agent])
      .map((step) => step.tool)
      .filter((tool): tool is string => tool !== undefined)
      .sort()
  assert.deepEqual(used('watch'), ['baori/picture-stuck', 'baori/picture-unhandled'])
  assert.deepEqual(used('brief'), [
    'baori/picture-measures',
    'baori/picture-stuck',
    'baori/picture-unhandled',
  ])
  assert.deepEqual(used('intake'), ['baori/picture-file', 'baori/picture-take'])
  for (const agent of agents) {
    for (const step of toolSteps(plans[agent])) {
      if (step.tool !== undefined) assert.ok(step.tool.startsWith('baori/'))
    }
  }
})

// @obligation AC-107
void test('AC-107: the pilot example loads the Brain module and reaches only the built-in baori connection and signed webhooks', () => {
  const pilot = fileURLToPath(new URL('../../../examples/pilot-brain/agents/', import.meta.url))
  const config = readFileSync(join(pilot, 'baori.config.ts'), 'utf8')
  assert.match(config, /modules: \['@baori\/brain'\]/u)
  const reached = readFileSync(join(pilot, 'config/connections.ts'), 'utf8')
  assert.deepEqual(
    [...reached.matchAll(/driver: '([\w-]+)'/gu)].map(([, driver]) => driver),
    ['baori', 'webhook', 'webhook'],
  )
  const entries = readFileSync(join(pilot, 'entries/brain.ts'), 'utf8')
  assert.match(entries, /scheduleBrain\(entry, \{ intake: Intake, watch: Watch, brief: Brief \}\)/u)
})

// @obligation AC-100
// @obligation AC-101
void test('AC-100 AC-101: intake reads the queue page by page in an each loop that files each happening', async () => {
  const { intake } = await plansOf()
  const [loop] = intake.steps as unknown as {
    kind: string
    tool: string
    itemKey: string
    steps: { tool: string }[]
  }[]
  assert.equal(loop?.kind, 'each')
  assert.equal(loop.tool, 'baori/picture-take')
  assert.equal(loop.itemKey, 'id')
  assert.deepEqual(
    loop.steps.map((step) => step.tool),
    ['baori/picture-file'],
  )
  const take = brainTools()['baori/picture-take']
  assert.deepEqual(take?.pages, {
    bookmark: 'cursor',
    next: 'next',
    items: 'happenings',
    id: 'id',
    size: 'limit',
  })
  const size = (take.input as { properties: { limit: { maximum: number } } }).properties.limit
  assert.equal(size.maximum, 500)
})

// @obligation AC-102
void test('AC-102: a batch is counted as filed, duplicate and failed, and an empty batch is all zero', () => {
  const results = [
    { status: 'filed' },
    { status: 'filed' },
    { status: 'duplicate' },
    { status: 'failed' },
  ] as const
  assert.deepEqual(countBatch(results), { filed: 2, duplicate: 1, failed: 1 })
  assert.deepEqual(countBatch([]), { filed: 0, duplicate: 0, failed: 0 })
  assert.deepEqual(new CountBatch().run({ results }), { filed: 2, duplicate: 1, failed: 1 })
})

const measures = {
  groups: [
    { group: 'customers', count: 2 },
    { group: 'money', count: 0 },
  ],
  kinds: [{ kind: 'signup', group: 'customers', count: 2, states: [{ state: 'new', count: 2 }] }],
  stuck: 1,
  unhandled: 2,
  queued: 3,
  joinFlags: 1,
}

// @obligation AC-104
void test('AC: the weekly brief (AC-104): measures, the stuck thing with kind and age, the unhandled count, no person', () => {
  const stuck = [
    {
      id: 'thing-1',
      kind: 'signup',
      group: 'customers',
      state: 'new',
      days: 8,
      holder: 'Jane Doe',
      email: 'jane@example.com',
    },
  ]
  const brief = composeBrief(measures, stuck, [
    { kind: 'invoice', what: 'paid', count: 2 },
    { kind: 'signup', what: 'cancelled', count: 1 },
  ])
  assert.equal(brief.measures.things, 2)
  assert.deepEqual(brief.stuck, [{ id: 'thing-1', kind: 'signup', days: 8 }])
  assert.equal(brief.unhandled, 3)
  for (const line of [
    '- customers: 2',
    '- signup: 2',
    '1 thing is stuck.',
    '- signup thing-1: 8 days',
    '3 happenings no agent handles.',
    '1 join flag for a person to settle.',
    '3 happenings still queued for intake.',
  ]) {
    assert.ok(brief.text.includes(line), `the brief says "${line}": ${brief.text}`)
  }
  assert.ok(!brief.text.includes('- money'), 'a group with nothing in it is left out')
  const everything = JSON.stringify(brief)
  assert.ok(!/Jane|jane@|example\.com/u.test(everything), 'the brief names no person')
  assert.deepEqual(composeBrief(measures, stuck, []), composeBrief(measures, stuck, []))
})

// @obligation AC-104
void test('AC-104: an empty picture gives a brief that says nothing is stuck, and a day is told as one day', () => {
  const empty = composeBrief(
    { groups: [], kinds: [], stuck: 0, unhandled: 0, queued: 0, joinFlags: 0 },
    [],
    [],
  )
  assert.ok(empty.text.includes('0 things in the picture.'))
  assert.ok(empty.text.includes('Nothing is stuck.'))
  const one = composeBrief(measures, [{ id: 'a', kind: 'k', group: 'g', state: 's', days: 1 }], [])
  assert.ok(one.text.includes('- k a: 1 day'))
  assert.ok(!one.text.includes('1 days'))
})

// @obligation AC-104
void test('AC-104: the watch sums the stuck things and the unhandled happenings', () => {
  const result = found({
    stuck: [{ id: 'a', kind: 'k', days: 9 }],
    unhandled: [{ count: 2 }, { count: 3 }],
  })
  assert.deepEqual(result, { stuck: [{ id: 'a', kind: 'k', days: 9 }], unhandled: 5 })
  assert.deepEqual(new Summarise().run({ stuck: [], unhandled: [] }), { stuck: [], unhandled: 0 })
})
