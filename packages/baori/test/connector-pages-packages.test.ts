import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { toolsOfPackage } from '../src/connectors/package/package-tools.js'

const packages = join(dirname(fileURLToPath(import.meta.url)), '..', '..')

interface Schema {
  readonly properties?: Readonly<Record<string, Schema>>
  readonly items?: Schema
}

/** Every package tool that declares pages, built as the build builds it. */
function pagedTools(): Map<string, ConnectorTool> {
  const found = new Map<string, ConnectorTool>()
  for (const entry of readdirSync(packages).filter((name) => name.startsWith('connector-'))) {
    const folder = join(packages, entry)
    const { baori: block } = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as {
      baori: ConnectorMetadata
    }
    const { tools } = block as { tools?: Readonly<Record<string, { pages?: object }>> }
    const declared = Object.values(tools ?? {}).some((tool) => tool.pages !== undefined)
    if (!declared) continue
    const name = entry.replace(/^connector-/, '')
    for (const [tool, made] of toolsOfPackage(
      name,
      { name: `@baori/${entry}`, folder, block },
      {},
    )) {
      if (made.pages !== undefined) found.set(tool, made)
    }
  }
  return found
}

void test('AC-5: every declared pages block is on a read tool and names fields its tool takes and gives', () => {
  const tools = pagedTools()
  assert.deepEqual([...tools.keys()].sort(), [
    'airtable/list-bases',
    'airtable/list-records',
    'google-drive/list-files',
    'google-workspace/list-events',
    'google-workspace/search-messages',
    'notion/query-database',
    'notion/read-blocks',
    'sharepoint/list-changes',
  ])
  for (const [name, tool] of tools) {
    const pages = tool.pages
    assert.ok(pages !== undefined)
    assert.equal(tool.access, 'read', name)
    const input = (tool.input as Schema).properties ?? {}
    const output = (tool.output as Schema).properties ?? {}
    for (const field of [pages.bookmark, pages.size].filter((value) => value !== undefined)) {
      assert.ok(field in input, `${name} takes no input field ${field}`)
    }
    for (const field of [pages.next, pages.items, pages.done].filter(
      (value) => value !== undefined,
    )) {
      assert.ok(field in output, `${name} gives no output field ${field}`)
    }
    const item = output[pages.items]?.items?.properties
    if (pages.id !== undefined && item !== undefined) {
      assert.ok(pages.id in item, `the items of ${name} have no field ${pages.id}`)
    }
  }
})
