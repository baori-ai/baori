import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { connector } from '../index.js'

const folder = join(import.meta.dirname, '..')
const spec = JSON.parse(readFileSync(join(folder, 'openapi.json'), 'utf8'))
const readme = readFileSync(join(folder, 'README.md'), 'utf8')

const operations = Object.values(spec.paths).flatMap((item) => Object.values(item))

void test('AC-28: the transport is mail, with no hosts, no server, no sign-in block and no webhook', () => {
  assert.equal(connector.transport, 'mail')
  assert.deepEqual(connector.hosts, [])
  assert.deepEqual(connector.env, [])
  assert.equal(spec.servers, undefined)
  assert.equal(connector.signIn, undefined)
  assert.equal(connector.webhook, undefined)
})

void test('AC-28: send-mail is a write with no idempotency key, and search-mail and read-mail are reads', () => {
  const access = Object.fromEntries(
    Object.entries(connector.tools).map(([name, tool]) => [name, tool.access]),
  )
  assert.deepEqual(access, { 'send-mail': 'write', 'search-mail': 'read', 'read-mail': 'read' })
  assert.deepEqual(connector.tools['send-mail'].idempotency, { accepted: false })
})

void test('AC-28: addresses, subjects and bodies are personal in every tool', () => {
  for (const [name, tool] of Object.entries(connector.tools)) {
    for (const field of ['from', 'subject']) assert.equal(tool.fields[field], 'personal', name)
  }
  assert.equal(connector.tools['send-mail'].fields.to, 'personal')
  assert.equal(connector.tools['send-mail'].fields.body, 'personal')
  assert.equal(connector.tools['read-mail'].fields.text, 'personal')
  assert.equal(connector.tools['read-mail'].fields.to, 'personal')
})

void test('AC-28: no tool takes raw message text, raw search syntax or a mailbox command', () => {
  const bodyOf = (operation) =>
    Object.keys(operation.requestBody?.content['application/json'].schema.properties ?? {})
  const paramsOf = (operation) => (operation.parameters ?? []).map(({ name }) => name)
  const inputs = operations.flatMap((operation) => [...paramsOf(operation), ...bodyOf(operation)])
  for (const name of ['raw', 'query', 'q', 'mailbox', 'flags', 'command']) {
    assert.equal(inputs.includes(name), false, name)
  }
})

void test('AC-28: the README says the password is secret, read through env(), and names its RFC sources', () => {
  assert.match(readme, /password is a secret setting/u)
  assert.match(readme, /env\('MAIL_PASSWORD'\)/u)
  for (const rfc of ['rfc8314', 'rfc5321', 'rfc9051', 'rfc4954', 'pkg.go.dev/net/smtp']) {
    assert.match(readme, new RegExp(rfc, 'u'))
  }
})
