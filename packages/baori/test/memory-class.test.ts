import assert from 'node:assert/strict'
import { test } from 'node:test'

import { z } from 'zod'

import { folder, Knowledge, Memory, source, Source } from '../src/index.js'

class CustomerNotes extends Memory {
  override readonly subject = 'customer'
  override readonly shape = z.object({ contacts: z.number().default(0) })
  override readonly purpose = 'Knows a returning customer.'
  override readonly keepDays = 30
  override readonly maxKb = 4
}

class Policies extends Knowledge {
  override readonly from = ['knowledge/policies', folder('knowledge/faq').dataClass('internal')]
  override readonly purpose = 'Answers from what the shop wrote down.'
}

void test('AC-63: a Memory class declares subject, shape, purpose, keepDays and maxKb', () => {
  const notes = new CustomerNotes()
  assert.equal(notes.key, 'customerNotes')
  assert.equal(notes.title, 'Customer notes')
  assert.equal(notes.subject, 'customer')
  assert.equal(notes.purpose, 'Knows a returning customer.')
  assert.equal(notes.keepDays, 30)
  assert.equal(notes.maxKb, 4)
  assert.equal(CustomerNotes.packageName, undefined)
})

void test('AC-63: a Memory with nothing declared has no subject, no retention and a 2 KB cap', () => {
  const bare = new Memory()
  assert.equal(bare.subject, undefined)
  assert.equal(bare.shape, undefined)
  assert.equal(bare.keepDays, undefined)
  assert.equal(bare.maxKb, 2)
})

void test('AC-63: a Knowledge class takes from, purpose and maxKb, with dataClass internal by default', () => {
  const set = new Policies()
  assert.equal(set.dataClass, 'internal')
  assert.equal(set.maxKb, 2)
  assert.equal(set.key, 'policies')
  assert.equal(new Knowledge().from, undefined)
})

void test('AC-67: folder and source give a folder and a connection source, each made stricter by dataClass', () => {
  assert.deepEqual(folder('knowledge/policies').spec, {
    kind: 'folder',
    location: 'knowledge/policies',
  })
  const drive = source('drive', 'Policies')
  assert.deepEqual(drive.spec, { kind: 'connection', location: 'Policies', connection: 'drive' })
  const strict = drive.dataClass('personal')
  assert.ok(strict instanceof Source)
  assert.equal(strict.spec.dataClass, 'personal')
  assert.equal(drive.spec.dataClass, undefined)
})
