import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { Connection, ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { packageSettings } from '../src/connectors/package/package-connection.js'
import { requireSigV4, sigv4Settings } from '../src/connectors/package/package-site.js'
import { toolsOfPackage } from '../src/connectors/package/package-tools.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const proofs = join(repo, 'runtime', 'internal', 'connector', 'testdata', 's3-tools.json')
const folder = join(repo, 'packages', 'connector-s3')
const block = (
  JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as { baori: ConnectorMetadata }
).baori
const account = 'example-reports'
const virtual = 'example-reports.s3.eu-west-1.amazonaws.com'
const built = (): Record<string, ConnectorTool> =>
  Object.fromEntries(
    toolsOfPackage('s3', { name: '@baori/connector-s3', folder, block }, { account }),
  )
const fieldsOf = (schema: unknown): string[] =>
  Object.keys((schema as { properties: object }).properties)
type Settings = Connection['settings']
const check = (settings: Settings, site = virtual): void => {
  requireSigV4(block, 's3', { settings: { account, region: 'eu-west-1', ...settings }, site })
}

void test('AC-44: the Go live proofs run the four S3 tools exactly as the build makes them', () => {
  const held = JSON.parse(readFileSync(proofs, 'utf8')) as { tools: Record<string, ConnectorTool> }
  assert.deepEqual(held.tools, built())
  assert.equal(Object.keys(held.tools).length, 4)
})

void test("AC-30: each S3 tool has its own method, path and fields, and none takes another's", () => {
  const tools = built()
  const shape = Object.entries(tools).map(([name, tool]) => [
    name,
    tool.access,
    tool.method,
    tool.path,
    fieldsOf(tool.input),
  ])
  assert.deepEqual(shape, [
    ['s3/get-object', 'read', 'GET', '/{Bucket}/{Key}', ['Bucket', 'Key', 'response-content-type']],
    ['s3/head-object', 'read', 'HEAD', '/{Bucket}/{Key}', ['Bucket', 'Key']],
    [
      's3/list-objects',
      'read',
      'GET',
      '/{Bucket}',
      ['Bucket', 'list-type', 'prefix', 'max-keys', 'continuation-token'],
    ],
    ['s3/put-object', 'write', 'PUT', '/{Bucket}/{Key}', ['Bucket', 'Key', 'body']],
  ])
  assert.deepEqual(tools['s3/put-object']?.request, {
    body: 'whole',
    encoding: 'text',
    in: { Bucket: 'path', Key: 'path' },
  })
  assert.deepEqual(fieldsOf(tools['s3/head-object']?.output), [
    'content-length',
    'content-type',
    'etag',
    'last-modified',
    'x-amz-version-id',
  ])
})

void test('AC-29: every S3 tool reaches only the bucket its connection names', () => {
  for (const [name, tool] of Object.entries(built())) {
    const bucket = (tool.input as { properties: Record<string, { const?: string }> }).properties
      .Bucket
    assert.equal(bucket?.const, account, name)
  }
})

void test('AC-66: an S3 connection reads its key and secret, and a plain region and addressing', () => {
  assert.deepEqual(block.signIn, { kind: 'key', sigv4: 's3' })
  const spec = packageSettings(block)
  assert.deepEqual(spec.accepts, ['key', 'secret', 'site', 'account', 'region', 'addressing'])
  assert.deepEqual(spec.plain, ['site', 'account', 'region', 'addressing'])
  assert.deepEqual(sigv4Settings({ ...block, signIn: { kind: 'key' } }), [])
  requireSigV4({ ...block, signIn: { kind: 'key' } }, 's3', { settings: {}, site: undefined })
})

void test('AC-66: a virtual host must start with the bucket, and path-style takes any public endpoint', () => {
  check({ addressing: 'virtual' })
  check({ addressing: 'path', region: 'auto' }, 'objects.example-storage.com')
  for (const settings of [
    { addressing: 'virtual', account: 'other-bucket' },
    { addressing: 'sideways' },
    { addressing: 'path', region: 'EU West' },
    { addressing: 'path', region: undefined },
  ]) {
    assert.throws(() => {
      check(settings as Settings)
    }, /needs (region|addressing)/u)
  }
  assert.throws(() => {
    requireSigV4(block, 's3', {
      settings: { account, region: 'eu-west-1', addressing: 'virtual' },
      site: undefined,
    })
  }, /needs addressing/u)
})
