import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'

import { protocolNames, readProtocol } from '../src/index.js'
import { protocolChecker, type ProtocolName } from '../src/pinning/protocol.js'

type Node = Record<string, unknown>

const sample = (name: string): Node =>
  JSON.parse(
    readFileSync(new URL(`../conformance/samples/${name}.json`, import.meta.url), 'utf8'),
  ) as Node

const writes = (name: ProtocolName, value: unknown): boolean =>
  protocolChecker(name, 'writer')(value)

// @obligation AC-34
// @obligation AC-37
void test('AC-34 AC-37: every protocol schema has a generated reader under reader/protocol', () => {
  const readers = readdirSync(new URL('../reader/protocol/', import.meta.url)).sort()
  assert.deepEqual(readers, protocolNames.map((name) => `${name}.json`).sort())
  for (const name of protocolNames) {
    const reader = JSON.parse(
      readFileSync(new URL(`../reader/protocol/${name}.json`, import.meta.url), 'utf8'),
    ) as Node
    assert.equal(reader.$id, `https://baori.ai/schema/reader/protocol/${name}.json`)
    assert.equal(JSON.stringify(reader).includes('"additionalProperties":false'), false, name)
  }
})

// @obligation AC-34
void test('AC-34: a desired state from the 1.0.0 shape and one from the newer writer both pass the reader', () => {
  const older = sample('desired-state')
  const newer = sample('desired-state-source-target')
  assert.equal('image_digest' in older, true)
  assert.equal('image_digest' in newer, false)
  const later = { ...newer, a_later_field: { added: true } }
  for (const document of [older, newer, later])
    assert.equal(readProtocol('desired-state', document).ok, true)
  assert.equal(writes('desired-state', later), false)
  assert.equal(readProtocol('desired-state', { environment: 'staging' }).ok, false)
})

// @obligation AC-34
// @obligation AC-37
void test('AC-34 AC-37: a sync reply and an observed state from the newer writer, and with a later field, pass the reader', () => {
  const reply = sample('sync-reply')
  const bundles = sample('sync-reply-bundles')
  for (const document of [reply, bundles, { ...bundles, a_later_bundle: 'x' }])
    assert.equal(readProtocol('sync-reply', document).ok, true)
  assert.equal(writes('sync-reply', { ...bundles, a_later_bundle: 'x' }), false)
  const observed = sample('observed-state-policy-counts')
  const later = { ...observed, a_later_count: 1 }
  assert.equal(readProtocol('observed-state', sample('observed-state')).ok, true)
  assert.equal(readProtocol('observed-state', later).ok, true)
  assert.equal(writes('observed-state', later), false)
})

// @obligation AC-34
void test('AC-34: the protocol checker is compiled once per mode and refuses a name it does not know', () => {
  assert.equal(protocolChecker('sync-call', 'reader'), protocolChecker('sync-call', 'reader'))
  assert.throws(() => protocolChecker('nothing' as ProtocolName, 'reader'), /no protocol schema/)
})
