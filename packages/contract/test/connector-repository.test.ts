import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { checkConnections, checkConnector } from '../src/index.js'

const read = (path: string): Record<string, unknown> =>
  JSON.parse(readFileSync(new URL(`../examples/${path}`, import.meta.url), 'utf8')) as Record<
    string,
    unknown
  >

void test('AC-26: a connector may name the github scheme, a repository allow list and a grant revoke with client basic auth', () => {
  const example = read('connectors/connector-repository.json')
  assert.equal(checkConnector(example).ok, true)
  const sha1 = { ...example, webhook: { signing: 'github-sha1', secret: 'REPOS_WEBHOOK_SECRET' } }
  assert.equal(checkConnector(sha1).ok, false)
  const scope = { ...example, signIn: { ...(example.signIn as object), grantedScope: 'semicolon' } }
  assert.equal(checkConnector(scope).ok, false)
})

void test('AC-26: every earlier signing scheme is accepted as before beside github', () => {
  const example = read('connectors/connector-repository.json')
  for (const signing of ['stripe', 'slack', 'hmac-sha256', 'hubspot-v3', 'github']) {
    const webhook = { signing, secret: 'REPOS_WEBHOOK_SECRET' }
    assert.equal(checkConnector({ ...example, webhook }).ok, true, signing)
  }
})

void test('AC-26: a compiled connection carries the listed repositories of its github signing', () => {
  assert.equal(checkConnections(read('connections/connections-repository.json')).ok, true)
})
