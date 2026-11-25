import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake from '../fake.js'
import { connector } from '../index.js'
import {
  assertFakeOffline,
  assertFieldsClassed,
  assertInstallsNothing,
  assertSuitePasses,
  connectorPackage,
  parametersAndAnswer,
} from '../../../test/connectors/package-support.js'

const { folder, spec, readme, operationOf } = connectorPackage(import.meta.dirname)

void test('AC-41: the connector suite, its source assertions included, passes on @baori/connector-sharepoint', async () => {
  await assertSuitePasses(folder, connector)
})

void test('AC-41: the guard signs in with client credentials for the tenant and the Graph default scope', () => {
  assert.deepEqual(connector.signIn, {
    kind: 'client-credentials',
    token: 'https://login.microsoftonline.com/{tenant}/oauth2/v2.0/token',
    scope: 'https://graph.microsoft.com/.default',
  })
  assert.deepEqual(connector.env, [
    'SHAREPOINT_TENANT',
    'SHAREPOINT_CLIENT_ID',
    'SHAREPOINT_CLIENT_SECRET',
  ])
  assert.match(readme, /`Sites\.Selected`/u)
  assert.match(readme, /live check is pending until a tenant is named/u)
})

void test('AC-41: the hosts are Graph and the sign-in host, and the site host is named on each connection', () => {
  assert.deepEqual(connector.hosts, ['graph.microsoft.com', 'login.microsoftonline.com'])
  assert.equal(connector.siteHost, '.sharepoint.com')
  assert.deepEqual(spec.servers, [{ url: connector.source.server }])
  assert.ok(operationOf('downloadFile').responses[302])
})

void test('AC-10: the source keeps the delta link, withdraws the deleted facet and reads within the drive', () => {
  const { changes, read } = connector.source
  assert.deepEqual(
    [changes.marker, changes.next, changes.done, changes.deleted, changes.location, changes.full],
    ['token', '@odata.nextLink', '@odata.deltaLink', 'deleted', 'drive_id', undefined],
  )
  assert.deepEqual([read.id, read.location], ['item_id', 'drive_id'])
  assert.ok(operationOf('listChanges').responses[410])
})

void test('every field of every tool has a data class, and no class names a field that is not there', () => {
  assertFieldsClassed(connector, operationOf, parametersAndAnswer)
})

void test('AC-10: the fake pages through the delta to its delta link, with a folder and a deleted item', () => {
  const first = fake['list-changes']({ drive_id: 'drive-policies' })
  assert.deepEqual(
    first.value.map(({ id, deleted, folder: kind }) => [
      id,
      deleted !== undefined,
      kind !== undefined,
    ]),
    [
      ['item-root', false, true],
      ['item-returns', false, false],
      ['item-old-returns', true, false],
    ],
  )
  assert.deepEqual(fake['list-changes'](), first)
  const last = fake['list-changes']({ drive_id: 'drive-policies', token: 'page-2' })
  assert.match(last['@odata.deltaLink'], /token=delta-1$/u)
  assert.deepEqual(fake['list-changes']({ token: last['@odata.deltaLink'] }).value, [])
  assert.deepEqual(fake['list-changes']({ token: 'unknown' }), first)
  assert.deepEqual(fake['download-file']({ drive_id: 'drive-policies', item_id: 'item-sizes' }), {
    content: 'Order half a size up for wide feet.\n',
    mediaType: 'text/plain',
  })
  assert.equal(fake['download-file']({ item_id: 'item-contract' }).mediaType, 'application/pdf')
  assert.deepEqual(fake['download-file'](), { content: '', mediaType: 'text/plain' })
})

void test('RL-bf60: on fakes the package reaches no network', async () => {
  await assertFakeOffline(folder, connector, fake)
})

void test('the package runs nothing on install and is published with provenance', () => {
  assertInstallsNothing(folder)
})
