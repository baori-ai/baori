import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { connectorFindings, connectorSuite } from 'baori/connector'

import fake from '../fake.js'
import { connector } from '../index.js'

const folder = join(import.meta.dirname, '..')
const broken = join(folder, '..', 'baori', 'test', '__fixtures__', 'connector-packages')
const spec = JSON.parse(readFileSync(join(folder, 'openapi.json'), 'utf8'))

const operationOf = (id) =>
  Object.values(spec.paths)
    .flatMap((item) => Object.values(item))
    .find((operation) => operation.operationId === id)

const bodyOf = (id) => operationOf(id).requestBody.content['application/json'].schema

const filterOf = (id) => bodyOf(id).properties.filterGroups.items.properties.filters.items

connectorSuite(folder)

void test('AC-1: the connector suite passes on @baori/connector-hubspot and fails on a broken package', async () => {
  assert.deepEqual(await connectorFindings(folder), [])
  assert.equal(connector.suite, 3)
  for (const name of ['write-unmarked', 'no-fake', 'host-undeclared']) {
    assert.notDeepEqual(await connectorFindings(join(broken, name)), [], name)
  }
})

void test('AC-10: each search fixes its property and operator, and its limit is 10 by default and at most 200', () => {
  const fixed = {
    searchContacts: ['email', 'EQ'],
    searchDeals: ['dealname', 'CONTAINS_TOKEN'],
    searchNotes: ['associations.contact', 'EQ'],
  }
  for (const [id, [name, operator]] of Object.entries(fixed)) {
    const { properties } = filterOf(id)
    assert.equal(properties.propertyName.const, name, id)
    assert.equal(properties.operator.const, operator, id)
    assert.deepEqual(bodyOf(id).properties.limit, {
      type: 'integer',
      minimum: 1,
      maximum: 200,
      default: 10,
    })
    assert.equal(filterOf(id).additionalProperties, false)
  }
  const words = new RegExp(filterOf('searchDeals').properties.value.pattern, 'u')
  for (const bad of ['dealname:x', 'a"b', 'a OR b)', 'amount>5', '(x']) {
    assert.equal(words.test(bad), false, bad)
  }
  const email = new RegExp(filterOf('searchContacts').properties.value.pattern, 'u')
  assert.equal(email.test('a@example.com propertyName:email'), false)
})

void test('AC-11: contact, deal and note ids are numeric before they enter a path or a filter', () => {
  const numeric = new RegExp(operationOf('getDeal').parameters[0].schema.pattern, 'u')
  for (const bad of ['abc', '1 OR 2', '../1', '1/2', '']) {
    assert.equal(numeric.test(bad), false, bad)
  }
  assert.equal(numeric.test('801'), true)
  const contact = new RegExp(operationOf('getContact').parameters[0].schema.pattern, 'u')
  assert.equal(contact.test('robin.example@example.com'), true)
  assert.equal(contact.test('../contacts'), false)
  assert.equal(filterOf('searchNotes').properties.value.pattern, '^[0-9]{1,20}$')
})

void test('AC-14: a note body holds at most 65,536 characters and needs its timestamp', () => {
  const note = bodyOf('createNote').properties.properties
  assert.equal(note.properties.hs_note_body.maxLength, 65536)
  assert.deepEqual(note.required, ['hs_note_body', 'hs_timestamp'])
})

void test('AC-18: pipeline and dealstage take internal ids, never labels', () => {
  const { pipeline, dealstage } = bodyOf('updateDeal').properties.properties.properties
  for (const field of [pipeline, dealstage]) {
    const id = new RegExp(field.pattern, 'u')
    assert.equal(id.test('Closed Won'), false)
    assert.equal(id.test('closedwon'), true)
  }
})

void test('FR-19: create-note fills its association, a contact 202 or a deal 214, never the model', () => {
  const { types } = bodyOf('createNote').properties.associations.items.properties
  assert.deepEqual(types.default, [
    { associationCategory: 'HUBSPOT_DEFINED', associationTypeId: 202 },
  ])
  assert.deepEqual(
    types.oneOf.map(({ const: [one] }) => one.associationTypeId),
    [202, 214],
  )
})

void test('FR-22: each write says that HubSpot accepts no idempotency key', () => {
  for (const name of ['create-contact', 'update-contact', 'update-deal', 'create-note']) {
    assert.deepEqual(connector.tools[name].idempotency, { accepted: false })
  }
})

void test('AC-18: the fake the suite loads refuses a dealstage label', () => {
  const label = { dealId: '801', properties: { dealstage: 'Closed Won' } }
  assert.throws(() => fake['update-deal'](label), /internal ids/u)
})
