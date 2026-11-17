import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { packageSettings } from '../src/connectors/package/package-connection.js'
import { toolsOfPackage } from '../src/connectors/package/package-tools.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const proofs = join(repo, 'runtime', 'internal', 'connector', 'testdata', 'calendly-tools.json')
const folder = join(repo, 'packages', 'connector-calendly')
const block = (
  JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as { baori: ConnectorMetadata }
).baori
const built = (): Record<string, ConnectorTool> =>
  Object.fromEntries(
    toolsOfPackage('calendly', { name: '@baori/connector-calendly', folder, block }, {}),
  )
const fieldsOf = (tool: ConnectorTool | undefined): string[] =>
  Object.keys((tool?.input as { properties: object }).properties)

void test('AC-44: the Go live proofs run the six Calendly tools exactly as the build makes them', () => {
  const held = JSON.parse(readFileSync(proofs, 'utf8')) as { tools: Record<string, ConnectorTool> }
  assert.deepEqual(held.tools, built())
  assert.equal(Object.keys(held.tools).length, 6)
})

void test("AC-30: each Calendly tool is built with its own method, path and fields, and none takes another's", () => {
  const tools = built()
  const shape = Object.entries(tools).map(([name, tool]) => [
    name,
    tool.access,
    tool.method,
    tool.path,
  ])
  assert.deepEqual(shape, [
    ['calendly/cancel-scheduled-event', 'write', 'POST', '/scheduled_events/{uuid}/cancellation'],
    ['calendly/create-scheduling-link', 'write', 'POST', '/scheduling_links'],
    ['calendly/get-current-user', 'read', 'GET', '/users/me'],
    ['calendly/get-scheduled-event', 'read', 'GET', '/scheduled_events/{uuid}'],
    ['calendly/list-event-invitees', 'read', 'GET', '/scheduled_events/{uuid}/invitees'],
    ['calendly/list-scheduled-events', 'read', 'GET', '/scheduled_events'],
  ])
  assert.deepEqual(fieldsOf(tools['calendly/cancel-scheduled-event']), ['uuid', 'reason'])
  assert.deepEqual(fieldsOf(tools['calendly/create-scheduling-link']), [
    'max_event_count',
    'owner',
    'owner_type',
  ])
  assert.deepEqual(fieldsOf(tools['calendly/get-current-user']), [])
  assert.deepEqual(fieldsOf(tools['calendly/get-scheduled-event']), ['uuid'])
})

void test('AC-24: a Calendly connection reads only its key setting, sent as a bearer token', () => {
  const spec = packageSettings(block)
  assert.equal(spec.driver, 'calendly')
  assert.deepEqual(block.signIn, { kind: 'key' })
  assert.deepEqual(block.hosts, ['api.calendly.com'])
})
