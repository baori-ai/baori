import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import {
  approversFormat,
  checkApprovers,
  checkConnector,
  checkEvent,
  explain,
  schemaIds,
  schemas,
} from '../src/index.js'

const here = dirname(fileURLToPath(import.meta.url))
const read = (...parts: string[]): string => readFileSync(join(here, '..', ...parts), 'utf8')
const example = (): Record<string, unknown> =>
  JSON.parse(read('examples', 'approvers', 'approvers.json')) as Record<string, unknown>
const person = (slack: string): unknown => ({
  format: 1,
  people: { sara: { roles: ['support-lead'], channels: { slack } } },
})

void test('AC-37: the example approvers file passes checkApprovers at the current format', () => {
  const result = checkApprovers(example())
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  assert.equal(example().format, approversFormat)
  assert.equal(schemaIds.approvers, (schemas.approvers as { $id: string }).$id)
})

void test('AC-143: an approvers file marks a person for personal data with true or false only', () => {
  const marked = (personalData: unknown): unknown => ({
    format: 1,
    people: { sara: { roles: [], channels: {}, personalData } },
  })
  assert.equal(checkApprovers(marked(true)).ok, true)
  assert.equal(checkApprovers(marked('yes')).ok, false)
})

void test('AC-41: an approvers file keys a person by Slack user id, never a name or an email', () => {
  assert.equal(checkApprovers(person('U01SUPPORT1')).ok, true)
  assert.equal(checkApprovers(person('Sara Lee')).ok, false)
  assert.equal(checkApprovers(person('sara@acme.example')).ok, false)
})

void test('AC-36: an approvers file keys a person in Teams by their directory object id only', () => {
  const teams = (id: string): unknown => ({
    format: 1,
    people: { sara: { roles: ['support-lead'], channels: { teams: id } } },
  })
  assert.equal(checkApprovers(teams('0b1c2d3e-0000-4000-8000-00000000a001')).ok, true)
  assert.equal(checkApprovers(teams('0B1C2D3E-0000-4000-8000-00000000A001')).ok, false)
  assert.equal(checkApprovers(teams('29:1presser')).ok, false)
  assert.equal(checkApprovers(teams('sara@acme.example')).ok, false)
})

void test('AC-38: a press refused for another tenant is an event naming who pressed', () => {
  const lines = read('examples', 'approvers', 'events.jsonl').trim().split('\n')
  const foreign = lines
    .map((line) => JSON.parse(line) as { value: { reason?: string; channelUser?: string } })
    .find(({ value }) => value.reason === 'other-tenant')
  assert.equal(foreign?.value.channelUser, '0b1c2d3e-0000-4000-8000-00000000a001')
})

void test('AC-37: an approvers file with an unknown field or format is refused', () => {
  assert.equal(checkApprovers({ ...example(), format: 2 }).ok, false)
  assert.equal(checkApprovers({ ...example(), workspace: 'T1' }).ok, false)
})

void test('the guard holds an equal copy of the approvers schema', () => {
  const guard = join(
    here,
    '..',
    '..',
    '..',
    'runtime',
    'internal',
    'approvers',
    'approvers.schema.json',
  )
  assert.equal(readFileSync(guard, 'utf8'), read('schema', 'approvers.json'))
})

void test('AC-42: a connector block may declare an approval channel with its scopes', () => {
  const block = JSON.parse(read('examples', 'connectors', 'connector-chat.json')) as Record<
    string,
    unknown
  >
  assert.equal(checkConnector(block).ok, true)
  assert.equal(checkConnector({ ...block, approvals: { channel: 'chat', scopes: [] } }).ok, false)
})

void test('AC-22: an answer refused from a channel is an event with its reason and no token', () => {
  const refused = {
    type: 'CUSTOM',
    seq: 9,
    runId: 'run_1',
    timestamp: 1,
    trace: { traceId: '4bf92f3577b34da6a3ce929d0e0e4736', spanId: '00f067aa0ba902b7' },
    name: 'approval.answer_refused',
    value: {
      approvalId: 'apr_1',
      step: { id: 'approve', path: 'approve', kind: 'approval', title: 'Approve' },
      via: 'slack',
      reason: 'unmapped',
      channelUser: 'U09NOBODY1',
    },
  }
  const result = checkEvent(refused)
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  const leaked = { ...refused, value: { ...refused.value, token: 'xoxb-1' } }
  assert.equal(checkEvent(leaked).ok, false)
})

void test('AC-12: notify.sent of a card carries the card state and thread, never a reply address', () => {
  const sent = {
    type: 'CUSTOM',
    seq: 3,
    runId: 'run_1',
    timestamp: 1,
    trace: { traceId: '4bf92f3577b34da6a3ce929d0e0e4736', spanId: '00f067aa0ba902b7' },
    name: 'notify.sent',
    value: {
      step: { id: 'approve', path: 'approve', kind: 'approval', title: 'Approve' },
      channel: 'slack',
      approvalId: 'apr_1',
      card: 'posted',
      thread: 'C01:1700000000.000100',
    },
  }
  assert.equal(checkEvent(sent).ok, true)
  assert.equal(checkEvent({ ...sent, value: { ...sent.value, responseUrl: 'x' } }).ok, false)
})

void test('AC-12: every line of the approval channel event example is a valid event', () => {
  const lines = read('examples', 'approvers', 'events.jsonl').trim().split('\n')
  for (const line of lines) {
    const result = checkEvent(JSON.parse(line))
    assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  }
})
