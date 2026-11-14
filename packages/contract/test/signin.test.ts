import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { checkConnections, checkConnector, explain } from '../src/index.js'

type Doc = Record<string, unknown>
const examples = join(dirname(fileURLToPath(import.meta.url)), '..', 'examples')
const read = (file: string): Doc => JSON.parse(readFileSync(join(examples, file), 'utf8')) as Doc

const person = {
  kind: 'person',
  authorize: 'https://accounts.example/auth',
  token: 'https://accounts.example/token',
  scopes: ['calendar.read'],
  revoke: 'https://accounts.example/revoke',
  query: 'access_token',
  expires: 1800,
}

const withConnection = (connection: Doc): Doc => ({
  format: 1,
  connections: { calendar: { driver: 'calendar', settings: {}, env: [], ...connection } },
})

void test('AC-64: a package declares authorize, token, scopes, revoke, query, expiry and the end-user mark', () => {
  const result = checkConnector({
    ...read('connectors/connector-source.json'),
    signIn: { ...person, endUser: true },
  })
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  for (const bad of [{ revoke: 'http://plain.example' }, { query: 'a b' }, { expires: 5 }])
    assert.equal(
      checkConnector({ ...read('connectors/connector-source.json'), signIn: { ...person, ...bad } })
        .ok,
      false,
    )
})

void test('AC-64: connections.json carries the revoke, query, expiry and an end-user mark only with a person sign-in', () => {
  const signIn = { ...person }
  const ok = checkConnections(withConnection({ signIn, endUser: true }))
  assert.ok(ok.ok, ok.ok ? '' : explain(ok.problems))
  assert.ok(checkConnections(withConnection({ signIn, endUser: false })).ok)
  const key = { kind: 'key' }
  assert.equal(checkConnections(withConnection({ signIn: key, endUser: true })).ok, false)
  assert.equal(checkConnections(withConnection({ endUser: true })).ok, false)
})
