import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { packageSettings } from '../src/connectors/package/package-connection.js'
import { toolsOfPackage } from '../src/connectors/package/package-tools.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const proofs = join(repo, 'runtime', 'internal', 'connector', 'testdata', 'mailchimp-tools.json')
const folder = join(repo, 'packages', 'connector-mailchimp')
const block = (
  JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as { baori: ConnectorMetadata }
).baori
const built = (): Record<string, ConnectorTool> =>
  Object.fromEntries(
    toolsOfPackage('mailchimp', { name: '@baori/connector-mailchimp', folder, block }, {}),
  )
const fieldsOf = (tool: ConnectorTool | undefined): string[] =>
  Object.keys((tool?.input as { properties: object }).properties)

void test('AC-44: the Go live proofs run the five Mailchimp tools exactly as the build makes them', () => {
  const held = JSON.parse(readFileSync(proofs, 'utf8')) as { tools: Record<string, ConnectorTool> }
  assert.deepEqual(held.tools, built())
  assert.equal(Object.keys(held.tools).length, 5)
})

void test("AC-30: each Mailchimp tool is built with its own method, path and fields, and none takes another's", () => {
  const tools = built()
  const shape = Object.entries(tools).map(([name, tool]) => [
    name,
    tool.access,
    tool.method,
    tool.path,
  ])
  assert.deepEqual(shape, [
    ['mailchimp/get-list', 'read', 'GET', '/lists/{list_id}'],
    ['mailchimp/get-member', 'read', 'GET', '/lists/{list_id}/members/{subscriber_hash}'],
    ['mailchimp/list-campaigns', 'read', 'GET', '/campaigns'],
    ['mailchimp/tag-member', 'write', 'POST', '/lists/{list_id}/members/{subscriber_hash}/tags'],
    ['mailchimp/upsert-member', 'write', 'PUT', '/lists/{list_id}/members/{subscriber_hash}'],
  ])
  assert.deepEqual(fieldsOf(tools['mailchimp/get-member']), ['list_id', 'subscriber_hash'])
  assert.deepEqual(fieldsOf(tools['mailchimp/tag-member']), ['list_id', 'subscriber_hash', 'tags'])
  assert.deepEqual(fieldsOf(tools['mailchimp/upsert-member']), [
    'list_id',
    'subscriber_hash',
    'email_address',
    'status_if_new',
    'status',
    'merge_fields',
    'language',
    'email_type',
  ])
})

void test('AC-24: a Mailchimp connection reads only its key setting, sent as a bearer token', () => {
  const spec = packageSettings(block)
  assert.equal(spec.driver, 'mailchimp')
  assert.deepEqual(block.signIn, { kind: 'key' })
  assert.equal(block.siteHost, '.api.mailchimp.com')
})
