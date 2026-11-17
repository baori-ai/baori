import { BASE, WEBHOOK } from './events.js'

export { events, headers } from './events.js'

const TABLE = 'tblFixture0000001'
const NAME = 'Tasks'
const NOW = '2026-11-17T09:00:00.000Z'

const fail = (status, type, message) => {
  throw new Error(`${status} ${type}: ${message}`)
}

const recordOf = (n, fields) => ({
  id: `recFixture000000${n}`,
  createdTime: `2026-11-1${n}T08:00:00.000Z`,
  fields,
})

const rows = new Map(
  [
    recordOf(1, { Name: 'Review Q3 budget', Status: 'Todo', Owner: 'robin.example@example.com' }),
    recordOf(2, { Name: 'Send the invoice', Status: 'Done' }),
    recordOf(3, { Name: 'Call the supplier', Status: 'Todo' }),
  ].map((one) => [one.id, one]),
)

const tableAt = (input) => {
  if (input.baseId !== BASE) fail(404, 'NOT_FOUND', 'Could not find what you are looking for')
  if (input.tableIdOrName !== TABLE && input.tableIdOrName !== NAME) {
    fail(404, 'TABLE_NOT_FOUND', 'Could not find table in this base')
  }
  return rows
}

const recordAt = (input) =>
  tableAt(input).get(input.recordId) ??
  fail(404, 'NOT_FOUND', 'Could not find what you are looking for')

const FORMULA = /^\{(\w+)\}\s*=\s*'([^']*)'$/u

const keeps = (formula) => {
  if (formula === undefined) return () => true
  const [, field, value] =
    FORMULA.exec(formula) ?? fail(422, 'INVALID_FILTER_BY_FORMULA', 'The formula is invalid')
  return (one) => one.fields[field] === value
}

function listRecords(input = {}) {
  const kept = [...tableAt(input).values()].filter(keeps(input.filterByFormula))
  const capped = kept.slice(0, input.maxRecords ?? kept.length)
  const start = Number.parseInt(input.offset ?? '0', 10) || 0
  const size = input.pageSize ?? 100
  const page = capped.slice(start, start + size)
  return start + size < capped.length
    ? { records: page, offset: String(start + size) }
    : { records: page }
}

const atMostTen = (records) => {
  if (!Array.isArray(records) || records.length === 0 || records.length > 10) {
    fail(422, 'INVALID_RECORDS', 'Between 1 and 10 records are taken in one request')
  }
  return records
}

let made = 3

function createRecords(input = {}) {
  tableAt(input)
  const created = atMostTen(input.records).map(({ fields }) => {
    made += 1
    return { id: `recFixtureNew${String(made).padStart(4, '0')}`, createdTime: NOW, fields }
  })
  for (const one of created) rows.set(one.id, one)
  return { records: created }
}

function updateRecords(input = {}) {
  tableAt(input)
  const changed = atMostTen(input.records).map(({ id, fields }) => {
    const held = recordAt({ ...input, recordId: id })
    return { ...held, fields: { ...held.fields, ...fields } }
  })
  for (const one of changed) rows.set(one.id, one)
  return { records: changed }
}

const schema = {
  tables: [
    {
      id: TABLE,
      name: NAME,
      primaryFieldId: 'fldFixture0000001',
      fields: [
        { id: 'fldFixture0000001', name: 'Name', type: 'singleLineText' },
        { id: 'fldFixture0000002', name: 'Status', type: 'singleSelect', options: { choices: [] } },
        { id: 'fldFixture0000003', name: 'Owner', type: 'email' },
      ],
      views: [{ id: 'viwFixture0000001', name: 'Grid view', type: 'grid' }],
    },
  ],
}

function listWebhookPayloads(input = {}) {
  if (input.baseId !== BASE || input.webhookId !== WEBHOOK) {
    fail(404, 'NOT_FOUND', 'Could not find what you are looking for')
  }
  const payload = {
    timestamp: NOW,
    baseTransactionNumber: 4,
    payloadFormat: 'v0',
    actionMetadata: {
      source: 'client',
      sourceMetadata: {
        user: {
          id: 'usrFixture0000001',
          email: 'robin.example@example.com',
          permissionLevel: 'create',
        },
      },
    },
    changedTablesById: {
      [TABLE]: {
        changedRecordsById: {
          recFixture0000001: { current: { cellValuesByFieldId: { fldFixture0000002: 'Done' } } },
        },
      },
    },
  }
  const cursor = input.cursor ?? 1
  return cursor > 1
    ? { cursor, mightHaveMore: false, payloads: [] }
    : { cursor: 2, mightHaveMore: false, payloads: [payload] }
}

export default {
  'list-records': listRecords,
  'get-record': (input = {}) => recordAt(input),
  'create-records': createRecords,
  'update-records': updateRecords,
  'list-bases': () => ({
    bases: [{ id: BASE, name: 'Project Tracker', permissionLevel: 'create' }],
  }),
  'get-base-schema': (input = {}) => {
    tableAt({ ...input, tableIdOrName: TABLE })
    return schema
  },
  'list-webhook-payloads': listWebhookPayloads,
}
