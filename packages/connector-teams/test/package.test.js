import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { connectorFindings } from 'baori/connector'

import fake from '../fake.js'
import { connector } from '../index.js'

const folder = join(import.meta.dirname, '..')
const spec = JSON.parse(readFileSync(join(folder, 'openapi.json'), 'utf8'))
const readme = readFileSync(join(folder, 'README.md'), 'utf8')
const reply = spec.paths['/v3/conversations/{conversationId}/activities'].post

void test('AC-36: the connector suite passes on @baori/connector-teams', async () => {
  assert.deepEqual(await connectorFindings(folder), [])
  assert.equal(connector.suite, 3)
})

void test('AC-37: answers are checked with the teams scheme against the bot app id, by name only', () => {
  assert.deepEqual(connector.webhook, { signing: 'teams', secret: 'TEAMS_APP_ID' })
  assert.deepEqual(connector.env, ['TEAMS_TENANT_ID', 'TEAMS_APP_ID', 'TEAMS_APP_PASSWORD'])
  assert.deepEqual(connector.signIn, {
    kind: 'client-credentials',
    token: 'https://login.microsoftonline.com/{tenant}/oauth2/v2.0/token',
    scope: 'https://api.botframework.com/.default',
  })
})

void test('AC-42: the package reaches the key set, the token address and the Bot Connector only', () => {
  assert.deepEqual(connector.hosts, [
    'login.botframework.com',
    'login.microsoftonline.com',
    'smba.trafficmanager.net',
  ])
  assert.deepEqual(spec.servers, [{ url: 'https://smba.trafficmanager.net/teams' }])
  assert.match(readme, /login\.botframework\.com\/v1\/\.well-known\/keys/u)
})

void test('AC-36: the package declares its Teams approval channel with the scope its tool needs', () => {
  assert.deepEqual(connector.approvals, { channel: 'teams', scopes: ['channelmessage.send.group'] })
  assert.deepEqual(connector.scopes, ['channelmessage.send.group'])
  assert.deepEqual(connector.tools['reply-in-thread'].scopes, connector.scopes)
})

void test('the one tool is a write that names every field it sends and reads', () => {
  const tool = connector.tools['reply-in-thread']
  assert.equal(tool.access, 'write')
  assert.deepEqual(tool.idempotency, { accepted: false })
  const body = reply.requestBody.content['application/json'].schema.properties
  const answer = reply.responses[200].content['application/json'].schema.properties
  const named = [reply.parameters[0].name, ...Object.keys(body), ...Object.keys(answer)].sort()
  assert.deepEqual(Object.keys(tool.fields), named)
})

void test('the fake posts a reply in its thread and gives the message id', () => {
  const thread = '19:refund@thread.tacv2;messageid=1767225600000'
  const sent = fake['reply-in-thread']({ conversationId: thread, type: 'message', text: 'Hello' })
  assert.match(sent.id, /^\d+$/u)
  assert.notEqual(fake['reply-in-thread']({}).id, sent.id)
})

void test('the package runs nothing on install and is private', () => {
  const manifest = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8'))
  assert.deepEqual(Object.keys(manifest.scripts), ['test'])
  assert.equal(manifest.private, true)
  assert.equal(manifest.type, 'module')
})
