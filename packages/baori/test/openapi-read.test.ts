import assert from 'node:assert/strict'
import { mkdtempSync, readFileSync, rmSync, statSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import type { CatalogCode } from '../src/index.js'
import { OPENAPI_SPEC_MAX_BYTES, readSpec } from '../src/connectors/openapi/read-spec.js'
import { refuses } from './__fixtures__/compile.js'
import { within } from './config-support.js'

const desk = readFileSync(join(import.meta.dirname, '__fixtures__/openapi/desk.json'), 'utf8')
const later = (run: () => unknown): Promise<unknown> => Promise.resolve().then(run)
const spec = (body: object): string => JSON.stringify({ openapi: '3.1.0', ...body })
const reading = (root: string, file = 'specs/desk.json') =>
  later(() => {
    const read = readSpec(root, 'desk', file)
    return read.whole(read.document)
  })

void test('a JSON description of the project is read, and a reference in the file is followed', () =>
  within({ 'specs/desk.json': desk }, async (root) => {
    await Promise.resolve()
    const read = readSpec(root, 'desk', 'specs/desk.json')
    assert.deepEqual([read.connection, read.file], ['desk', 'specs/desk.json'])
    const paths = read.document.paths as Record<string, Record<string, unknown>>
    const [id] = read.whole(paths['/tickets/{id}']?.parameters) as { name: string }[]
    assert.equal(id?.name, 'id')
    const whole = JSON.stringify(read.whole(read.document))
    assert.equal(whole.includes('$ref'), false)
  }))

void test('a YAML description is read the same, in a .yaml and in a .yml file', () =>
  within(
    {
      'specs/desk.yaml': 'openapi: 3.0.0\npaths:\n  /a:\n    get:\n      operationId: getA\n',
      'specs/desk.yml': 'openapi: "3.1.1"\npaths: {}\n',
    },
    async (root) => {
      await Promise.resolve()
      const read = readSpec(root, 'desk', 'specs/desk.yaml')
      assert.deepEqual(read.document.paths, { '/a': { get: { operationId: 'getA' } } })
      assert.deepEqual(readSpec(root, 'desk', 'specs/desk.yml').document.paths, {})
    },
  ))

void test('a reference into another file of the project is followed, from that file on', () =>
  within(
    {
      'specs/desk.json': spec({ paths: { $ref: './parts/paths.yaml#/all' } }),
      'specs/parts/paths.yaml':
        'all:\n  /a:\n    $ref: "#/one"\none:\n  get:\n    $ref: ../desk.json#/x~1y\n',
    },
    async (root) => {
      writeFileSync(
        join(root, 'specs/desk.json'),
        spec({ paths: { $ref: './parts/paths.yaml#/all' }, 'x/y': [7] }),
      )
      assert.deepEqual(await reading(root), {
        openapi: '3.1.0',
        paths: { '/a': { get: [7] } },
        'x/y': [7],
      })
    },
  ))

const refused: readonly (readonly [string, CatalogCode, Record<string, string>, string?])[] = [
  ['a missing file', 'connector-spec-missing', {}],
  ['a path that leaves the project', 'connector-spec-outside', {}, '../desk.json'],
  ['an absolute path', 'connector-spec-outside', {}, '/etc/desk.json'],
  ['a file that is not JSON', 'connector-spec-unreadable', { 'specs/desk.json': '{' }],
  ['a file that is a list', 'connector-spec-unreadable', { 'specs/desk.json': '[]' }],
  [
    'a file of another kind',
    'connector-spec-unreadable',
    { 'specs/desk.txt': 'x' },
    'specs/desk.txt',
  ],
  ['Swagger 2.0', 'connector-spec-version', { 'specs/desk.json': '{"swagger":"2.0"}' }],
  ['OpenAPI 4.0', 'connector-spec-version', { 'specs/desk.json': '{"openapi":"4.0.0"}' }],
  [
    'a reference to a web address',
    'connector-ref-remote',
    { 'specs/desk.json': spec({ a: { $ref: 'https://desk.example/spec.json#/a' } }) },
  ],
  [
    'a reference to a file outside the project',
    'connector-ref-outside',
    { 'specs/desk.json': spec({ a: { $ref: '../../outside.json#/a' } }) },
  ],
  [
    'a reference to nothing',
    'connector-ref-missing',
    { 'specs/desk.json': spec({ a: { $ref: '#/components/schemas/Gone' } }) },
  ],
  [
    'a reference to a missing file',
    'connector-ref-missing',
    { 'specs/desk.json': spec({ a: { $ref: './gone.json#/a' } }) },
  ],
  [
    'a reference that loops',
    'connector-ref-loop',
    { 'specs/desk.json': spec({ a: { items: { $ref: '#/a' } } }) },
  ],
]

for (const [what, code, files, file] of refused) {
  void test(`AC-38: ${what} stops with a sentence that names the connection`, () =>
    within({ 'app/x.ts': '', ...files }, async (root) => {
      const message = await refuses(reading(root, file), code)
      assert.match(message, /[Cc]onnection desk/u)
      assert.doesNotMatch(message, /\n/u)
    }))
}

void test('AC-38: a description or a reference that is a link out of the project is not read', () =>
  within({ 'specs/in.json': spec({ a: { $ref: './link.json#/a' } }) }, async (root) => {
    const outside = mkdtempSync(join(tmpdir(), 'baori-outside-'))
    try {
      writeFileSync(join(outside, 'secret.json'), '{"openapi":"3.1.0","a":"outside-marker"}')
      symlinkSync(join(outside, 'secret.json'), join(root, 'specs/link.json'))
      const linked = await refuses(reading(root, 'specs/link.json'), 'connector-spec-missing')
      const followed = await refuses(reading(root, 'specs/in.json'), 'connector-ref-outside')
      assert.equal(`${linked}${followed}`.includes('outside-marker'), false)
    } finally {
      rmSync(outside, { recursive: true, force: true })
    }
  }))

void test('a setting that names no file is refused as a missing description', () =>
  within({}, async (root) => {
    for (const named of [undefined, '', 7]) {
      await refuses(
        later(() => readSpec(root, 'desk', named)),
        'connector-spec-missing',
      )
    }
  }))

void test('AC-5: a YAML description that does not parse names its file, line and column', () =>
  within({ 'specs/desk.yaml': 'openapi: 3.1.0\npaths: {a: 1\n' }, async (root) => {
    const message = await refuses(reading(root, 'specs/desk.yaml'), 'connector-spec-unreadable')
    assert.match(message, /specs\/desk\.yaml of connection desk/)
    assert.match(message, /does not parse as YAML at line 3, column 1\./)
  }))

void test('AC-12: an API description just over the byte cap is refused before it is parsed', () =>
  within(
    {
      'specs/at.yaml': `openapi: 3.1.0\npaths: {}\n#${'x'.repeat(OPENAPI_SPEC_MAX_BYTES - 27)}\n`,
      'specs/over.yaml': `openapi: 3.1.0\npaths: {}\n#${'x'.repeat(OPENAPI_SPEC_MAX_BYTES - 26)}\n`,
    },
    async (root) => {
      await Promise.resolve()
      assert.equal(statSync(join(root, 'specs/at.yaml')).size, OPENAPI_SPEC_MAX_BYTES)
      assert.equal(readSpec(root, 'desk', 'specs/at.yaml').document.openapi, '3.1.0')
      const message = await refuses(reading(root, 'specs/over.yaml'), 'connector-spec-unreadable')
      assert.match(message, new RegExp(`over the ${String(OPENAPI_SPEC_MAX_BYTES)} byte cap`))
    },
  ))
