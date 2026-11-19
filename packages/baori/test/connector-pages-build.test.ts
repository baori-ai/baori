import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { ConnectorMetadata, Pages } from '@baori/contract'

import { toolsOfPackage } from '../src/connectors/package/package-tools.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const folder = join(repo, 'packages', 'connector-airtable')
const NAME = '@baori/connector-airtable'

const pagedBlock = (pages: Pages): ConnectorMetadata => {
  const block = (
    JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as { baori: ConnectorMetadata }
  ).baori
  const listing = block.tools['list-records']
  assert.ok(listing !== undefined)
  return { ...block, tools: { ...block.tools, 'list-records': { ...listing, pages } } }
}

void test('AC-5: a read tool declared with pages carries its pages block into the compiled tool', () => {
  const pages = { bookmark: 'offset', next: 'offset', items: 'records', id: 'id', size: 'pageSize' }
  const tools = Object.fromEntries(
    toolsOfPackage('airtable', { name: NAME, folder, block: pagedBlock(pages) }),
  )
  assert.deepEqual(tools['airtable/list-records']?.pages, pages)
  assert.equal(tools['airtable/get-record']?.pages, undefined)
})

void test('AC-5: a pages block whose bookmark is no input field of the tool stops the build', () => {
  const pages = { bookmark: 'pageToken', next: 'offset', items: 'records' }
  assert.throws(
    () => toolsOfPackage('airtable', { name: NAME, folder, block: pagedBlock(pages) }),
    /tool list-records pages by the input field pageToken, which its operation does not take/,
  )
})
