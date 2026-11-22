import assert from 'node:assert/strict'
import { test } from 'node:test'

import { brainGroups, defaultStuckDays, type Connections } from '@baori/contract'

import { compileBrain } from '../src/brain/define-brain.js'
import { noStates, unknownGroup, unknownInputConnection } from '../src/brain/errors.js'
import { drivers } from '../src/connections/drivers.js'
import { BuildError } from '../src/errors/BuildError.js'
import { compileLearning } from '../src/learning/define-learning.js'
import {
  badAgents,
  badSurprising,
  badZone,
  outsideFile,
  surprisingWithoutTuners,
  unknownTicketConnection,
} from '../src/learning/errors.js'
import { compileUsage } from '../src/usage/define-usage.js'
import { memoryHome, noDocumentHome, unknownConnection } from '../src/usage/errors.js'

const connections: Connections = {
  format: 1,
  connections: {
    crm: { driver: 'http', settings: {}, env: [], hosts: ['crm.example.com'] },
  },
}

const noConnections: Connections = { format: 1, connections: {} }

const refused = (run: () => unknown, code: string, mentions: RegExp): void => {
  assert.throws(
    run,
    (error: unknown) =>
      error instanceof BuildError &&
      (error.code as string) === code &&
      mentions.test(error.message),
  )
}

void test('every built-in driver names which of its settings are secret', () => {
  const secret = (driver: string, setting: string): boolean | undefined =>
    drivers.get(driver)?.secret(setting)
  assert.equal(secret('fakes', 'token'), false)
  assert.equal(secret('agent', 'url'), false)
  assert.equal(secret('baori', 'token'), false)
  assert.equal(secret('otlp', 'headers.x-team'), true)
  assert.equal(secret('otlp', 'url'), false)
  assert.equal(secret('postgres', 'url'), true)
  assert.equal(secret('postgres', 'host'), false)
  assert.equal(secret('mysql', 'dsn'), true)
  assert.equal(secret('mysql', 'port'), false)
  assert.equal(secret('http', 'headers.authorization'), true)
  assert.equal(secret('mcp', 'headers.accept'), false)
  assert.equal(secret('openapi', 'token'), true)
})

void test('compileBrain keeps each kind with its stuck age and copies the inputs and floors', () => {
  const group = brainGroups[0]
  const compiled = compileBrain(
    {
      kinds: {
        lead: { group, states: ['new', 'won'], match: ['email'], personal: ['email'] },
        order: { group, states: ['open'], stuckDays: 3 },
      },
      inputs: [{ connection: 'crm', events: ['lead.created'] }],
      floors: [],
    },
    connections,
  )
  assert.equal(compiled.kinds.lead?.stuckDays, defaultStuckDays)
  assert.deepEqual(compiled.kinds.lead.match, ['email'])
  assert.deepEqual(compiled.kinds.lead.personal, ['email'])
  assert.equal(compiled.kinds.order?.stuckDays, 3)
  assert.equal(compiled.kinds.order.match, undefined)
  assert.deepEqual(compiled.inputs, [{ connection: 'crm', events: ['lead.created'] }])
  assert.deepEqual(compiled.floors, [])
  assert.deepEqual(compileBrain(undefined, connections).kinds, {})
})

void test('compileBrain refuses a kind under no group, a kind with no states and an unknown input', () => {
  const group = brainGroups[0]
  refused(
    () => compileBrain({ kinds: { lead: { group: 'nowhere', states: ['new'] } } }, connections),
    'brain-unknown-group',
    /the kind lead under the group nowhere/u,
  )
  refused(
    () => compileBrain({ kinds: { lead: { group, states: [] } } }, connections),
    'brain-no-states',
    /gives the kind lead no states/u,
  )
  refused(
    () =>
      compileBrain({ kinds: {}, inputs: [{ connection: 'shop', events: ['x'] }] }, noConnections),
    'brain-unknown-connection',
    /The connections are: none\./u,
  )
  assert.match(unknownGroup('lead', 'nowhere', []).message, /The groups are: none\./u)
  assert.equal(noStates('lead').code, 'brain-no-states')
  assert.match(unknownInputConnection('shop', ['crm', 'mail']).message, /crm, mail/u)
})

void test('compileLearning refuses a bad surprising setting, a bad zone and an unknown ticket connection', () => {
  const tuned = (surprising: unknown): unknown => ({ tuners: ['owner'], surprising })
  refused(
    () => compileLearning(tuned({ Refund: {} }), connections),
    'learning-bad-surprising',
    /is not an agent name/u,
  )
  refused(
    () => compileLearning(tuned({ refund: { anomalyFactor: 1 } }), connections),
    'learning-bad-surprising',
    /anomalyFactor above 1/u,
  )
  refused(
    () => compileLearning(tuned({ refund: { signals: ['nope'] } }), connections),
    'learning-bad-surprising',
    /names the signal "nope"/u,
  )
  refused(
    () => compileLearning(tuned({ refund: { signals: 'failure' } }), connections),
    'learning-bad-surprising',
    /names the signal "failure"/u,
  )
  refused(() => compileLearning({ zone: 'Mars/Base' }, connections), 'learning-bad-zone', /Mars/u)
  refused(
    () => compileLearning({ tickets: 'jira' }, noConnections),
    'learning-unknown-connection',
    /The connections are: none\./u,
  )
  const settled = compileLearning(
    tuned({ refund: { anomalyFactor: 3, signals: ['failure', 'failure'] }, triage: 'loud' }),
    connections,
  )
  assert.deepEqual(settled.surprising, {
    refund: { anomalyFactor: 3, signals: ['failure'] },
    triage: {},
  })
})

void test('the learning messages name what was found and what to write instead', () => {
  assert.match(unknownTicketConnection('jira', ['crm']).message, /The connections are: crm\./u)
  assert.match(surprisingWithoutTuners([]).message, /for none,/u)
  assert.equal(badSurprising('refund', 'is wrong').code, 'learning-bad-surprising')
  assert.match(badAgents('is a number').message, /agents is a number\./u)
  assert.match(badZone('Mars').message, /"Mars" is not a time zone/u)
  assert.match(outsideFile('config/other.ts').message, /config\/other\.ts calls defineLearning/u)
})

void test('compileUsage keeps memory in the run database and refuses any other memory home', () => {
  assert.deepEqual(compileUsage(undefined, connections).memory, { home: 'run-database' })
  refused(
    () => compileUsage({ memory: { home: 'crm' } }, connections),
    'usage-memory-home',
    /homes memory on crm/u,
  )
  refused(
    () => compileUsage({ memory: 'crm' }, connections),
    'usage-memory-home',
    /homes memory on undefined/u,
  )
  assert.match(unknownConnection('faq', 'crm', []).message, /The connections are: none\./u)
  assert.match(unknownConnection('faq', 'crm', ['a', 'b']).message, /The connections are: a, b\./u)
  assert.match(
    noDocumentHome({ set: 'faq', name: 'crm', driver: 'http', why: 'declares no documentHome' })
      .message,
    /its driver http declares no documentHome/u,
  )
  assert.equal(memoryHome('crm').code, 'usage-memory-home')
})
