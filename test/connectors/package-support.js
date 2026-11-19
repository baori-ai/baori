import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { connectorFindings } from 'baori/connector'

const broken = join(
  import.meta.dirname,
  '..',
  '..',
  'packages',
  'baori',
  'test',
  '__fixtures__',
  'connector-packages',
)

/** The package a test folder belongs to: its folder, its API description, its README. */
export function connectorPackage(testFolder) {
  const folder = join(testFolder, '..')
  const spec = JSON.parse(readFileSync(join(folder, 'openapi.json'), 'utf8'))
  const readme = readFileSync(join(folder, 'README.md'), 'utf8')
  const operations = Object.values(spec.paths).flatMap((item) => Object.values(item))
  const operationOf = (id) => operations.find((operation) => operation.operationId === id)
  return { folder, spec, readme, operations, operationOf }
}

/** Every field a schema names, its nested objects and the items of its arrays included. */
export const fieldsOf = (schema) =>
  Object.entries(schema?.properties ?? {}).flatMap(([name, inner]) => [
    name,
    ...fieldsOf(inner),
    ...fieldsOf(inner.items),
  ])

/** Every field a schema names and the fields of its nested objects, not of its arrays. */
export const nestedFieldsOf = (schema) =>
  Object.entries(schema?.properties ?? {}).flatMap(([name, inner]) => [
    name,
    ...nestedFieldsOf(inner),
  ])

/** The fields a schema names at its top level only. */
export const topFieldsOf = (schema) => Object.keys(schema?.properties ?? {})

/** Every field a schema names, reading an array's items when it holds no properties itself. */
export const propertiesOf = (schema) =>
  Object.entries(schema?.properties ?? schema?.items?.properties ?? {}).flatMap(([name, inner]) => [
    name,
    ...propertiesOf(inner),
  ])

/** The parameters and the request body fields of an operation. */
export const inputOf = (operation, fields = fieldsOf) => [
  ...(operation.parameters ?? []).map(({ name }) => name),
  ...Object.values(operation.requestBody?.content ?? {}).flatMap(({ schema }) => fields(schema)),
]

/** The input fields of an operation and the fields of its 200 answer. */
export const inputAndAnswerOf = (operation, fields = fieldsOf) => [
  ...inputOf(operation, fields),
  ...fields(operation.responses[200].content['application/json'].schema),
]

/** The fields of the 200 answer of an operation, or the downloaded content and its type. */
export const answered = (operation) => {
  const json = operation.responses[200].content['application/json']
  return json === undefined ? ['content', 'mediaType'] : propertiesOf(json.schema)
}

/** The parameters of an operation and the fields of its 200 answer. */
export const parametersAndAnswer = (operation) => [
  ...operation.parameters.map(({ name }) => name),
  ...answered(operation),
]

/** The suite of version 3 passes on the package with no finding. */
export async function assertSuitePasses(folder, connector) {
  assert.deepEqual(await connectorFindings(folder), [])
  assert.equal(connector.suite, 3)
}

/** The suite passes on the package and still fails on each broken fixture package. */
export async function assertSuiteHolds(folder, connector) {
  await assertSuitePasses(folder, connector)
  for (const name of ['write-unmarked', 'no-fake', 'host-undeclared']) {
    assert.notDeepEqual(await connectorFindings(join(broken, name)), [], name)
  }
}

/** Each tool's data classes name exactly the fields the operation behind it names. */
export function assertFieldsClassed(connector, operationOf, named) {
  for (const [name, tool] of Object.entries(connector.tools)) {
    const fields = named(operationOf(tool.operation))
    assert.deepEqual(Object.keys(tool.fields).sort(), [...new Set(fields)].sort(), name)
  }
}

/** The suite and every tool of the fake run with fetch refusing, and nothing reaches it. */
export async function assertFakeOffline(folder, connector, fake) {
  const reached = []
  const original = globalThis.fetch
  globalThis.fetch = (address) => {
    reached.push(String(address))
    throw new Error('no network on fakes')
  }
  try {
    assert.deepEqual(await connectorFindings(folder), [])
    for (const tool of Object.keys(connector.tools)) fake[tool]({})
  } finally {
    globalThis.fetch = original
  }
  assert.deepEqual(reached, [])
}

/** The package runs nothing on install, is private and is an ES module. */
export function assertInstallsNothing(folder) {
  const manifest = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8'))
  assert.deepEqual(Object.keys(manifest.scripts), ['test'])
  assert.equal(manifest.private, true)
  assert.equal(manifest.type, 'module')
}

/** Adds the two tests every connector package passes on fakes: it reaches no network, and it installs nothing. */
export function testOfflineAndInert(folder, connector, fake) {
  void test('RL-bf60: on fakes the package reaches no network', async () => {
    await assertFakeOffline(folder, connector, fake)
  })
  void test('the package runs nothing on install and is private', () => {
    assertInstallsNothing(folder)
  })
}
