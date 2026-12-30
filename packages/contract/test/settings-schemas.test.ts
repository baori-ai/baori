// @obligation AC-1 AC-2 AC-3
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'
import type { ValidateFunction } from 'ajv/dist/2020.js'

import { checkSignerRequest, schemaVersions, sha256Of, versionedSchemas } from '../src/index.js'
import { payloadTypes } from '../src/signing/index.js'
import { settingTableData, type SettingDeclaration } from '../src/types.js'
import { newAjv } from '../src/validate.js'

type Node = Record<string, unknown>

const read = (path: string): string => readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')
const json = (path: string): Node => JSON.parse(read(path)) as Node
const defsOf = (path: string): Record<string, Node> => json(path).$defs as Record<string, Node>
const names = ['code-settings.json', 'config-version.json'] as const
const configType = 'application/vnd.baori.config-version.v1+json'
const locationType = 'application/vnd.baori.location-request.v1+json'
const gateType = 'application/vnd.baori.gate-request.v1+json'
const exportType = 'application/vnd.baori.crypto-export.v1+json'

/** Compiles one definition of a contract schema, writer or reader, with common.json beside it. */
function compile(dir: 'schema' | 'reader', file: string, def: string): ValidateFunction {
  const ajv = newAjv()
  const schema = json(`${dir}/${file}`)
  ajv.addSchema(schema)
  if (file !== 'common.json') ajv.addSchema(json(`${dir}/common.json`))
  const check = ajv.getSchema(`${String(schema.$id)}#/$defs/${def}`)
  assert.ok(check, `${file} has $defs.${def}`)
  return check
}

/** Every object node of a schema that lists properties, so each can be checked for closedness. */
function objectNodes(node: unknown, found: Node[] = []): Node[] {
  if (Array.isArray(node)) node.forEach((item) => objectNodes(item, found))
  else if (typeof node === 'object' && node !== null) {
    const n = node as Node
    if (n.properties !== undefined && n.type === 'object') found.push(n)
    for (const [key, value] of Object.entries(n)) if (key !== 'const') objectNodes(value, found)
  }
  return found
}

void test('AC-1: the code settings and config version schemas are draft 2020-12, closed and at 1.0.0', () => {
  for (const name of names) {
    const schema = json(`schema/${name}`)
    assert.equal(schema.$schema, 'https://json-schema.org/draft/2020-12/schema', name)
    assert.equal(schema.$id, `https://baori.ai/schema/${name.replace('.json', '')}/v1.json`)
    assert.equal(schema['x-baori-contract-version'], '1.0.0', name)
    assert.equal(schema.additionalProperties, false, name)
    for (const node of objectNodes(schema)) assert.equal(node.additionalProperties, false, name)
  }
  const common = defsOf('schema/common.json')
  assert.equal(common.settingValue?.additionalProperties, false)
})

void test('AC-1: both schemas are published rows with their sha256, and the guard counts 76 schemas', () => {
  assert.equal(versionedSchemas.length, 76)
  for (const name of [...names, 'common.json']) {
    assert.deepEqual(schemaVersions[name], {
      version: '1.0.0',
      sha256: sha256Of(read(`schema/${name}`)),
      mark: 'published',
    })
  }
})

void test('AC-1: the README lists both schemas in the published set', () => {
  const readme = read('README.md')
  const section = readme.slice(readme.indexOf('## Versions and the published set'))
  const list = section.slice(
    section.indexOf('The published set'),
    section.indexOf('Every other schema is internal'),
  )
  assert.ok(list.includes('`code-settings`'))
  assert.ok(list.includes('`config-version`'))
})

void test('AC-2: the payload type list holds the config version type before the location request, the gate request and the key export, in TS as in common.json', () => {
  const listed = (defsOf('schema/common.json').payloadType?.enum ?? []) as string[]
  assert.equal(listed.at(-4), configType)
  assert.equal(listed.at(-3), locationType)
  assert.equal(listed.at(-2), gateType)
  assert.equal(listed.at(-1), exportType)
  assert.equal(listed.indexOf(configType), listed.length - 4)
  assert.deepEqual([...payloadTypes], listed)
  const reader = defsOf('reader/common.json').payloadType?.['x-known-values'] as string[]
  assert.deepEqual(reader, listed)
})

void test('AC-2: Go names the config version payload type before the location request, the gate request and the key export, in the order of common.json', () => {
  const bundle = read('../../runtime/internal/dsse/bundle.go')
  assert.match(
    bundle,
    /PayloadTypeConfigVersion\s+PayloadType = "application\/vnd\.baori\.config-version\.v1\+json"/,
  )
  const goTest = read('../../runtime/internal/dsse/dsse_test.go')
  const order = /func TestPayloadTypesEqualCommonJSON[\s\S]*?got := strs\(([\s\S]*?)\)\n/.exec(
    goTest,
  )
  const listed = (order?.[1] ?? '').split(',').map((name) => name.trim())
  assert.equal(listed.at(-4), 'dsse.PayloadTypeConfigVersion')
  assert.equal(listed.at(-3), 'dsse.PayloadTypeLocationRequest')
  assert.equal(listed.at(-2), 'dsse.PayloadTypeGateRequest')
  assert.equal(listed.at(-1), 'dsse.PayloadTypeCryptoExport')
  assert.equal(listed.length, payloadTypes.length)
  for (const dir of ['writer', 'reader'] as const) {
    const copy = read(`../../runtime/internal/contract/schemas/${dir}/common.json`)
    assert.equal(copy, read(`${dir === 'writer' ? 'schema' : 'reader'}/common.json`), dir)
  }
})

void test('AC-2: a signer helper request to sign a config version validates', () => {
  const request = {
    protocol: 1,
    op: 'sign',
    key_id: 'owner-laptop',
    payload_type: configType,
    pae_base64: 'AAAA',
  }
  assert.equal(checkSignerRequest(request).ok, true)
  assert.equal(checkSignerRequest({ ...request, payload_type: 'text/plain' }).ok, false)
})

void test('AC-3: the generators run fresh give the committed types and readers', () => {
  const outputs = ['src/types.ts', ...names.map((name) => `reader/${name}`), 'reader/common.json']
  const before = outputs.map((path) => read(path))
  for (const script of ['generate-types.ts', 'generate-readers.ts']) {
    const path = new URL(`../scripts/${script}`, import.meta.url).pathname
    execFileSync(process.execPath, ['--import', 'tsx', path], { stdio: 'ignore' })
  }
  assert.deepEqual(
    outputs.map((path) => read(path)),
    before,
    'run npm run generate and npm run generate:readers',
  )
})

void test('AC-3: settingTableData is the settingTable const of code-settings.json, and the const passes its schema', () => {
  const table = defsOf('schema/code-settings.json').settingTable
  assert.deepEqual(settingTableData, table?.const)
  const check = compile('schema', 'code-settings.json', 'settingTable')
  assert.equal(check(settingTableData), true, JSON.stringify(check.errors))
})

void test('AC-3: every row has key, type, unit, bounds, layer and change rule, with min at most max', () => {
  const fields = ['key', 'type', 'unit', 'bounds', 'layer', 'target', 'change'] as const
  for (const row of settingTableData) {
    for (const field of fields) assert.notEqual(row[field], undefined, `${row.key} ${field}`)
    assert.ok(row.bounds.min <= row.bounds.max, row.key)
  }
  const keys = settingTableData.map((row) => row.key)
  assert.equal(new Set(keys).size, keys.length, 'each setting is defined once')
  assert.deepEqual(defsOf('schema/common.json').settingKey?.enum, keys)
})

void test('AC-3: a declaration missing its change rule or its bounds is refused by the schema', () => {
  const check = compile('schema', 'code-settings.json', 'declaration')
  const row = settingTableData.find((each) => each.key === 'budget.month.money')
  assert.ok(row)
  assert.equal(check(row), true)
  const without = (field: keyof SettingDeclaration): Node =>
    Object.fromEntries(Object.entries(row).filter(([key]) => key !== field))
  assert.equal(check(without('change')), false)
  assert.equal(check(without('bounds')), false)
  assert.equal(check({ ...row, bounds: { min: 0 } }), false)
  assert.equal(check({ ...row, change: 'sometimes' }), false)
})

void test('AC-3: the most runs per day row takes its bounds from environments.json', () => {
  const environments = defsOf('schema/environments.json').environmentEntry as {
    properties: {
      limits: { properties: { max_runs_per_day: { minimum: number; maximum: number } } }
    }
  }
  const limit = environments.properties.limits.properties.max_runs_per_day
  const row = settingTableData.find((each) => each.key === 'runs.max_per_day')
  assert.deepEqual(row?.bounds, { min: limit.minimum, max: limit.maximum })
})

void test('AC-3: a setting value must have the shape its type names, and a role is never an address', () => {
  const check = compile('schema', 'common.json', 'settingValue')
  const roles = { key: 'approval.roles', target: 'issue_refund', type: 'roles' }
  assert.equal(check({ ...roles, value: ['finance-lead'] }), true)
  assert.equal(check({ ...roles, value: ['ada@example.com'] }), false)
  assert.equal(check({ ...roles, value: 'finance-lead' }), false)
  const route = { key: 'alert.route', type: 'route' }
  assert.equal(check({ ...route, value: 'role:on-call' }), true)
  assert.equal(check({ ...route, value: 'mailto:ada@example.com' }), false)
  assert.equal(check({ key: 'pause', type: 'switch', value: 'yes' }), false)
  assert.equal(check({ key: 'budget.park.wait', type: 'duration', value: '2d' }), true)
  assert.equal(check({ key: 'budget.park.wait', type: 'duration', value: 'two days' }), false)
})

void test('AC-3: the writer refuses an unknown setting key and the reader reads it', () => {
  const value = { key: 'workers.count', type: 'integer', value: 2 }
  assert.equal(compile('schema', 'common.json', 'settingValue')(value), false)
  assert.equal(compile('reader', 'common.json', 'settingValue')(value), true)
})

/** Every value listed under an enum anywhere in a schema node. */
function enumsOf(node: unknown, found = new Set<unknown>()): Set<unknown> {
  if (typeof node !== 'object' || node === null) return found
  for (const [key, value] of Object.entries(node as Node)) {
    if (key === 'enum' && Array.isArray(value)) value.forEach((item) => found.add(item))
    else enumsOf(value, found)
  }
  return found
}

/** Every scalar of a parsed example, keys left out. */
function scalarsOf(node: unknown, found = new Set<unknown>()): Set<unknown> {
  if (typeof node === 'object' && node !== null)
    Object.values(node).forEach((one) => scalarsOf(one, found))
  else found.add(node)
  return found
}

void test('AC-3: the settings table example is the table and each layer example is a valid declaration', () => {
  assert.deepEqual(json('examples/code-settings/settings-table.json'), settingTableData)
  const check = compile('schema', 'code-settings.json', 'declaration')
  const layers = json('examples/code-settings/layers.json') as unknown as SettingDeclaration[]
  for (const row of layers) assert.equal(check(row), true, JSON.stringify(check.errors))
  const shown = new Set([...settingTableData, ...layers].map((row) => row.layer))
  assert.deepEqual([...shown].sort(), [
    'code',
    'environment',
    'permission-snapshot',
    'runtime-secret',
  ])
})

void test('AC-3: every enum value of both settings schemas occurs in a settings example', () => {
  const seen = new Set<unknown>()
  for (const folder of ['code-settings', 'config-version'])
    for (const file of readdirSync(new URL(`../examples/${folder}`, import.meta.url)))
      scalarsOf(json(`examples/${folder}/${file}`), seen)
  const wanted = new Set<unknown>()
  for (const name of names) enumsOf(json(`schema/${name}`), wanted)
  assert.ok(wanted.size >= 20)
  assert.deepEqual(
    [...wanted].filter((value) => !seen.has(value)),
    [],
  )
})
