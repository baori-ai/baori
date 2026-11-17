import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { checkConnections, checkConnector } from '../src/index.js'

const read = (path: string): Record<string, unknown> =>
  JSON.parse(readFileSync(new URL(`../examples/${path}`, import.meta.url), 'utf8')) as Record<
    string,
    unknown
  >

void test('AC-46: a person sign-in may read its granted scopes as entra, and a connection carries it', () => {
  const example = read('connectors/connector-entra.json')
  assert.equal(checkConnector(example).ok, true)
  assert.equal(checkConnections(read('connections/connections-entra.json')).ok, true)
  const scope = { ...example, signIn: { ...(example.signIn as object), grantedScope: 'graph' } }
  assert.equal(checkConnector(scope).ok, false)
})

void test('AC-41: a composed query may be a quoted OData $search, and only a lone leading $ is taken', () => {
  const example = read('connectors/connector-entra.json')
  const tools = example.tools as Record<string, { compose: Record<string, unknown> }>
  const withParam = (param: string, quoted: unknown = true): Record<string, unknown> => ({
    ...example,
    tools: {
      'search-messages': {
        ...tools['search-messages'],
        compose: { ...tools['search-messages']?.compose, param, quoted },
      },
    },
  })
  assert.equal(checkConnector(withParam('$search')).ok, true)
  assert.equal(checkConnector(withParam('q', false)).ok, true)
  for (const bad of ['$$search', 'se$arch', '$', '$search=x']) {
    assert.equal(checkConnector(withParam(bad)).ok, false, bad)
  }
  assert.equal(checkConnector(withParam('$search', 'yes')).ok, false)
})
