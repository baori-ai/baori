import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { checkConnector, checkConnections, explain } from '../src/index.js'

type Doc = Record<string, unknown>

const here = dirname(fileURLToPath(import.meta.url))
const read = (name: string): Doc =>
  JSON.parse(readFileSync(join(here, '..', 'examples', 'connectors', name), 'utf8')) as Doc
const site = (): Doc => read('connector-site.json')
const signIn = (): Doc => site().signIn as Doc
const compiled = {
  kind: 'person',
  authorize: 'https://acme.helpdesk.example/oauth/authorizations/new',
  token: 'https://acme.helpdesk.example/oauth/tokens',
  revoke: 'https://acme.helpdesk.example/api/v2/oauth/tokens/current',
  revokeMethod: 'DELETE',
  tokenScope: true,
  rotatesRefresh: true,
  scopes: ['read'],
}
const withoutSite = (change: Doc): Doc => {
  const rest = site()
  Reflect.deleteProperty(rest, 'siteHost')
  return { ...rest, hosts: ['api.helpdesk.example'], ...change }
}

void test('AC-3: the connector-site example validates with a {site} sign-in and empty hosts', () => {
  const result = checkConnector(site())
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
})

void test('AC-3: a sign-in address naming {site} is refused when the package declares no siteHost', () => {
  for (const address of ['authorize', 'token', 'revoke']) {
    const named = { ...signIn(), [address]: 'https://{site}/oauth/x' }
    const plain = {
      ...signIn(),
      authorize: 'https://a.example/auth',
      token: 'https://a.example/token',
      revoke: 'https://a.example/revoke',
    }
    assert.equal(checkConnector(withoutSite({ signIn: { ...plain, ...named } })).ok, false, address)
    assert.equal(checkConnector(withoutSite({ signIn: plain })).ok, true, address)
  }
})

void test('AC-3: empty hosts are accepted only with siteHost', () => {
  assert.equal(checkConnector({ ...site(), hosts: [] }).ok, true)
  const plain = {
    ...signIn(),
    authorize: 'https://a.example/auth',
    token: 'https://a.example/token',
    revoke: 'https://a.example/revoke',
  }
  assert.equal(checkConnector(withoutSite({ hosts: [], signIn: plain })).ok, false)
})

void test('AC-3: {site} stands only for the whole host, never part of one', () => {
  const inside = { ...signIn(), token: 'https://{site}.evil.example/token' }
  assert.equal(checkConnector({ ...site(), signIn: inside }).ok, false)
})

void test('FR-5: tokenScope is a yes or no, and revokeMethod is POST or DELETE', () => {
  assert.equal(checkConnector({ ...site(), signIn: { ...signIn(), tokenScope: 'yes' } }).ok, false)
  for (const method of ['POST', 'DELETE']) {
    const ok = checkConnector({ ...site(), signIn: { ...signIn(), revokeMethod: method } }).ok
    assert.equal(ok, true, method)
  }
  assert.equal(
    checkConnector({ ...site(), signIn: { ...signIn(), revokeMethod: 'GET' } }).ok,
    false,
  )
})

void test('FR-7: rotatesRefresh is a yes or no on a sign-in and on its compiled connection', () => {
  assert.equal(
    checkConnector({ ...site(), signIn: { ...signIn(), rotatesRefresh: 'yes' } }).ok,
    false,
  )
  const connection = { driver: 'helpdesk', env: [], signIn: { ...compiled, rotatesRefresh: 'yes' } }
  const result = checkConnections({ format: 1, connections: { desk: connection } })
  assert.equal(result.ok, false)
})

void test('FR-13: an option names a tool, a field, the far side values and a default, none empty', () => {
  const { statuses: option } = site().options as { statuses: Doc }
  for (const change of [{ values: [] }, { default: [] }, { tool: undefined }, { extra: 1 }]) {
    const options = { statuses: { ...option, ...change } }
    assert.equal(checkConnector({ ...site(), options }).ok, false, JSON.stringify(change))
  }
})

void test('FR-11: a composed query names its parameter, a fixed first term and a prefix per field', () => {
  const tools = site().tools as { search: Doc }
  const { search } = tools
  const compose = search.compose as Doc
  for (const change of [
    { first: 'type ticket' },
    { terms: {} },
    { terms: { status: 'status:open' } },
    { param: 'a b' },
  ]) {
    const changed = { ...search, compose: { ...compose, ...change } }
    const result = checkConnector({ ...site(), tools: { ...tools, search: changed } })
    assert.equal(result.ok, false, JSON.stringify(change))
  }
})

void test('FR-8: a compiled connection carries tokenScope, rotatesRefresh and the DELETE revoke method', () => {
  const connections = {
    format: 1,
    connections: {
      desk: {
        driver: 'helpdesk',
        settings: { site: 'acme.helpdesk.example' },
        env: [],
        signIn: compiled,
      },
    },
  }
  const result = checkConnections(connections)
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
})
