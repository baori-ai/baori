import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkConnector, type Connections, type ConnectorMetadata } from '@baori/contract'

import { committedTools } from '../src/connectors/committed-tools.js'
import { checkPins } from '../src/connectors/mcp/check-pins.js'
import { diffPins } from '../src/connectors/mcp/pin-diff.js'
import { readPin } from '../src/connectors/mcp/pin-file.js'
import {
  mcpPackageConnection,
  mcpPackagesOf,
  withPackageClasses,
  packageAnswers,
  packageListing,
} from '../src/connectors/package/package-mcp.js'
import {
  packagePin,
  packageReads,
  seedPackagePins,
  type Seeding,
} from '../src/connectors/package/package-mcp-pins.js'
import type { ConnectorPackage } from '../src/connectors/package/registry.js'
import { within } from './config-support.js'
import { packagesFolder } from './connectors/suite-support.js'

const folder = join(packagesFolder, 'mcp-tracker')
const manifest = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as {
  name: string
  baori: unknown
}
const checked = checkConnector(manifest.baori)
assert.ok(checked.ok)
const pack: ConnectorPackage = { name: manifest.name, folder, block: checked.value }

const plain = {
  driver: 'tracker',
  settings: {},
  env: [{ setting: 'key', key: 'TRACKER_TOKEN' }],
} as unknown as Connections['connections'][string]
const connections: Connections = {
  format: 1,
  connections: { issues: mcpPackageConnection(plain, pack) },
}

const seeding = (root: string, keys: Record<string, string> = {}): Seeding => ({
  root,
  connections,
  packages: [pack],
  environment: keys,
  marks: () => ({ read: new Set(), granted: new Set() }),
  say: () => undefined,
  warn: () => undefined,
})

void test('AC-14: a package connection compiles as an mcp connection on its server, its key the token', () => {
  const made = connections.connections.issues
  assert.ok(made !== undefined)
  assert.equal(made.driver, 'mcp')
  assert.equal(made.settings.url, 'https://mcp.tracker.example/mcp')
  assert.deepEqual(made.env, [{ setting: 'token', key: 'TRACKER_TOKEN' }])
  assert.deepEqual(made.hosts, ['mcp.tracker.example'])
  assert.deepEqual([...mcpPackagesOf(connections, [pack]).keys()], ['issues'])
  assert.deepEqual(packageReads(connections, [pack])('issues'), ['search-issues'])
  assert.equal(packageReads(connections, [pack])('other'), undefined)
})

void test('AC-14: the shipped pin and answers become the connection pin and answers, by its name', () => {
  assert.equal(packageListing(pack).tools.length, 2)
  assert.equal(packageAnswers(pack, 'issues').connection, 'issues')
  const pin = packagePin(pack, 'issues')
  assert.equal(pin.connection, 'issues')
  assert.deepEqual(pin.read, ['search-issues'])
})

void test('AC-16: offline, a pin that differs from the package stops the build, and with the key it is left to the server', () =>
  within({}, async (root) => {
    const lines: string[] = []
    seedPackagePins({ ...seeding(root), say: (line) => lines.push(line) })
    assert.match(lines[0] ?? '', /issues: pinned 2 tools from @baori\/connector-tracker/u)
    assert.deepEqual(readPin(root, 'issues')?.read, ['search-issues'])
    seedPackagePins(seeding(root))
    const marked = { ...pack, block: { ...pack.block, mcp: { ...pack.block.mcp, read: [] } } }
    const changed = { ...seeding(root), packages: [marked as ConnectorPackage] }
    const warned: string[] = []
    assert.throws(() => {
      seedPackagePins({ ...changed, warn: (line) => warned.push(line) })
    }, /lists its tools differently/u)
    assert.match(warned.join('\n'), /marked read was/u)
    seedPackagePins({ ...changed, environment: { TRACKER_TOKEN: 'set' } })
    return Promise.resolve()
  }))

void test('AC-61: a block with no mcp server is refused where a server is needed', () => {
  const bare = { ...pack, block: { ...pack.block, mcp: undefined } as unknown as ConnectorMetadata }
  assert.throws(() => packageListing(bare), /names no MCP server/u)
})

void test('AC-15: a changed read marking alone is a change of the tool, and the same marking is none', () => {
  const before = packagePin(pack, 'issues')
  const after = { ...before, read: [] }
  const changes = diffPins(before, after)
  assert.deepEqual(
    changes.map(({ tool, lines }) => [tool, lines]),
    [['search-issues', ['marked read was', 'marked write is']]],
  )
  assert.deepEqual(diffPins(before, structuredClone(before)), [])
  const unmarked = {
    format: before.format,
    connection: 'issues',
    protocol: before.protocol,
    tools: before.tools,
  }
  assert.deepEqual(diffPins(unmarked, structuredClone(unmarked)), [])
})

const installed = Object.fromEntries(
  ['package.json', 'pinned.json', 'answers.json'].map((file) => [
    `node_modules/@baori/connector-tracker/${file}`,
    readFileSync(join(folder, file), 'utf8'),
  ]),
)

void test('AC-14: with no pin committed yet the committed tools come from the installed package', () =>
  within(
    {
      ...installed,
      'package.json': JSON.stringify({ dependencies: { '@baori/connector-tracker': '0.1.0' } }),
    },
    (root) => {
      const tools = committedTools(root, connections, () => undefined)
      assert.ok(JSON.stringify(tools).includes('issues/search-issues'))
      const search = JSON.stringify(tools.tools['issues/search-issues']?.input)
      assert.match(search, /"query":\{[^}]*"dataClass":"internal"/u)
      const other = withPackageClasses([['x/y', { connection: 'x' } as never]], connections, [pack])
      assert.deepEqual(other[0]?.[1], { connection: 'x' })
      return Promise.resolve()
    },
  ))

void test('AC-19: a package that signs in keeps its sign-in on the connection, and its key setting as it is', () => {
  const signed = mcpPackageConnection(plain, pack, {
    signIn: { kind: 'key', header: 'X-Vendor-Key' },
  })
  assert.deepEqual(signed.signIn, { kind: 'key', header: 'X-Vendor-Key' })
  assert.deepEqual(signed.env, [{ setting: 'key', key: 'TRACKER_TOKEN' }])
})

void test('AC-15: with the key set the server list is compared with the pin, read marks included', () =>
  within({}, async (root) => {
    seedPackagePins(seeding(root))
    const listing = packageListing(pack)
    const run = {
      ...seeding(root, { TRACKER_TOKEN: 'set' }),
      environment: { TRACKER_TOKEN: 'set' },
      list: () => Promise.resolve(listing),
      readOf: packageReads(connections, [pack]),
    }
    const pins = await checkPins(run)
    assert.deepEqual(pins.get('issues')?.read, ['search-issues'])
    const unmarked = { ...run, readOf: () => [] }
    const warned: string[] = []
    await assert.rejects(
      checkPins({ ...unmarked, warn: (line) => warned.push(line) }),
      /differently/u,
    )
    assert.match(warned.join('\n'), /issues\/search-issues changed/u)
  }))
