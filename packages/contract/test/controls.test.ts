import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import {
  checkControls,
  checkEvent,
  controlTable,
  customEventNames,
  runStatuses,
  schemaIds,
  schemas,
} from '../src/index.js'

const words = {
  pause: [
    'Queued for later',
    'Finishes',
    'Keep waiting',
    'Skipped, shown as skipped',
    'Accepted; resumes after unpause',
  ],
  stop: ['Refused', 'Stops at the next checkpoint', 'Cancelled, with a reason', 'Off', 'Refused'],
  emergencyStop: [
    'Refused at once',
    'Stops at the next checkpoint',
    'Held, not cancelled',
    'Off',
    'Held',
  ],
}

void test('FR-5 INV-1: the B7 table is defined once as data, word for word', () => {
  assert.deepEqual(
    controlTable.columns.map((column) => column.name),
    ['New runs', 'Running work', 'Parked runs', 'Schedules', 'Tickets that arrive'],
  )
  assert.deepEqual(
    controlTable.rows.map((row) => [row.name, row.undoName]),
    [
      ['Pause', 'Unpause'],
      ['Stop', 'Undo stop'],
      ['Emergency stop', 'Undo emergency stop'],
    ],
  )
  for (const row of controlTable.rows) {
    assert.deepEqual(Object.values(row.cells), words[row.action])
  }
  assert.equal(schemaIds.controls, (schemas.controls as { $id: string }).$id)
})

void test('AC-42: the run statuses include queued and held and the control event is in the enum', () => {
  assert.ok(runStatuses.includes('queued') && runStatuses.includes('held'))
  assert.ok(customEventNames.includes('control.applied'))
  const event = {
    type: 'CUSTOM',
    runId: 'run_1',
    timestamp: 1,
    name: 'control.applied',
    value: { action: 'stop', who: 'ops', reason: 'a bad deploy', at: '2026-11-18T12:00:00Z' },
  }
  const checked = checkEvent(event)
  assert.ok(checked.ok, JSON.stringify(checked))
  assert.equal(checkEvent({ ...event, value: { action: 'lift', who: 'ops', at: 'x' } }).ok, false)
})

void test('FR-41: a controls answer is checked against its schema', () => {
  const answer = {
    state: { action: 'pause', revision: 1, who: 'ops', at: '2026-11-18T12:00:00Z' },
    table: controlTable,
    queued: 2,
    heldRuns: [{ id: 'run_1', agent: 'refund', status: 'held' }],
  }
  assert.ok(checkControls(answer).ok)
  assert.equal(checkControls({ ...answer, state: { action: 'lift', revision: 1 } }).ok, false)
  assert.equal(checkControls({ ...answer, table: { columns: [], rows: [] } }).ok, false)
})

void test('AC-1: a record of a release says how many runs moved, 0 included, and which runs were named', () => {
  const answerOf = (more: object): boolean =>
    checkControls({
      state: { action: 'none', revision: 2 },
      table: controlTable,
      records: [
        {
          ...{ seq: 1, action: 'release', outcome: 'applied', who: 'ops', before: 'none' },
          ...{ at: '2026-11-18T12:00:00Z', ...more },
        },
      ],
    }).ok
  for (const more of [
    {},
    { runs: 2 },
    { runs: 0, named: ['run_1'] },
    { named: ['run_1', 'run_2'] },
  ])
    assert.ok(answerOf(more), JSON.stringify(more))
  for (const more of [{ named: [] }, { named: 'run_1' }, { named: [7] }, { runs: -1 }])
    assert.equal(answerOf(more), false, JSON.stringify(more))
})

const examples = join(dirname(fileURLToPath(import.meta.url)), '..', 'examples', 'controls')
const example = (name: string): string => readFileSync(join(examples, name), 'utf8')

void test('RL-6288: the controls examples are valid answers and control events', () => {
  for (const name of ['answer.json', 'paused.json']) {
    const checked = checkControls(JSON.parse(example(name)))
    assert.ok(checked.ok, `${name}: ${JSON.stringify(checked)}`)
  }
  const lines = example('events.jsonl').trim().split('\n')
  const actions = lines.map((line) => {
    const event = JSON.parse(line) as { value: { action: string } }
    assert.ok(checkEvent(event).ok, line)
    return event.value.action
  })
  assert.deepEqual(new Set(actions).size, 8)
})
