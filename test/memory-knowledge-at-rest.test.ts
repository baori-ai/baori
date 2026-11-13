import assert from 'node:assert/strict'
import { DatabaseSync } from 'node:sqlite'
import { after, before, test } from 'node:test'

import { optInProof } from './go-proofs/runner.js'
import { customOf, planted, shop, ticket, withoutKeys } from './stories/triage-story.js'
import { finished, startRig, type Rig, type StreamEvent } from './worker-harness.js'

const canaryKey = 'sk-ant-canary-key-5512'
const canarySubject = 'C-CANARY-4417'
const canaryPersonal = 'anna.canary@acme.example'
const canaries = [canaryKey, canarySubject, canaryPersonal]

let rig: Rig
const streams: StreamEvent[][] = []
const reports: unknown[] = []

before(async () => {
  withoutKeys()
  process.env.ANTHROPIC_API_KEY = canaryKey
  await planted()
  rig = await startRig({ root: shop, agent: 'triage' })
  const plan = await rig.guard.post('/api/knowledge/sync/plan', { set: 'policies' })
  const token = (plan.json as { token?: string }).token
  const applied = await rig.guard.post('/api/knowledge/sync/apply', {
    set: 'policies',
    token,
    goAhead: true,
  })
  reports.push(plan.json, applied.json)
  for (const body of ['My order has not arrived.', 'Still nothing. My parcel has not arrived.']) {
    const runId = await rig.guard.start(
      'triage',
      ticket({ id: 'T-31', customerId: canarySubject, orderId: 'A-1002', body }),
    )
    streams.push(await rig.guard.events(runId, finished))
  }
  await rig.guard.post('/api/subjects/show', { kind: 'customer', id: canarySubject })
})

after(async () => {
  Reflect.deleteProperty(process.env, 'ANTHROPIC_API_KEY')
  await rig.stop()
})

/** A stored number or blob as text, so a scan reads every byte a row holds. */
const asText = (_key: string, value: unknown): unknown => {
  if (typeof value === 'bigint') return String(value)
  return value instanceof Uint8Array ? Buffer.from(value).toString('latin1') : value
}

/** Every row of every table of the store file, as text. */
const storedRows = (): string => {
  const db = new DatabaseSync(rig.guard.store, { readOnly: true, readBigInts: true })
  try {
    const tables = db
      .prepare("SELECT name FROM sqlite_master WHERE type = 'table'")
      .all()
      .map((row) => String(row.name))
    return JSON.stringify(
      tables.map((table) => db.prepare(`SELECT * FROM "${table}"`).all()),
      asText,
    )
  } finally {
    db.close()
  }
}

void test('AC-8: no canary key, subject id or personal value is in any event, log, report or stored row, run rows included', () => {
  const places = {
    events: JSON.stringify(streams),
    log: rig.guard.log(),
    'sync report': JSON.stringify(reports),
    'stored rows': storedRows(),
  }
  assert.ok(places['stored rows'].length > 0, 'the store file was not read')
  assert.ok(places.log.length > 0, 'the guard log was not read')
  for (const [place, text] of Object.entries(places))
    for (const canary of canaries) assert.ok(!text.includes(canary), `${canary} is in the ${place}`)
})

void test('AC-56: the read-in event of a triage run carries counts and outcomes only', () => {
  const synced = streams.flatMap((events) => {
    const value = customOf(events, 'knowledge.synced')
    return value === undefined ? [] : [value]
  })
  for (const value of synced)
    for (const [field, held] of Object.entries(value))
      assert.ok(
        typeof held === 'number' || field === 'set' || field === 'outcome',
        `${field} is ${JSON.stringify(held)}`,
      )
})

void test(
  'AC-8: no secret, subject id or personal field is in the store files or rows in clear',
  optInProof(
    'internal/store/embedded/TestAC8AC9NoSecretOrPersonalFieldIsInTheStoreFilesInClear',
    'internal/store/postgres/TestAC4NoSubjectIDOrPersonalFieldIsInMemoryRecordsInClearOnPostgres',
    'internal/store/postgres/TestAC8NoSubjectIDOrPersonalFieldIsInTheRunRowsInClearOnPostgres',
  ),
)
