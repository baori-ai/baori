import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { requireAccount } from '../src/connectors/package/account/package-account.js'
import { toolsOfPackage } from '../src/connectors/package/package-tools.js'
import { EnvironmentsRefusal } from '../src/environments/names.js'
import { ciRefusalLine } from '../src/release/ci/ci-line.js'
import type { Git } from '../src/release/source/git.js'
import { sourceArchiveOf } from '../src/release/source/source-archive.js'
import { env, openConfig } from '../src/connections/env.js'
import { compileSignIn } from '../src/signin/define-signin.js'

openConfig()

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const metadataOf = (folder: string): ConnectorMetadata =>
  (
    JSON.parse(readFileSync(join(repo, 'packages', folder, 'package.json'), 'utf8')) as {
      baori: ConnectorMetadata
    }
  ).baori
const builtOf = (
  name: string,
  settings: Record<string, unknown>,
): Record<string, ConnectorTool> => {
  const folder = join(repo, 'packages', `connector-${name}`)
  const block = metadataOf(`connector-${name}`)
  return Object.fromEntries(
    toolsOfPackage(name, { name: `@baori/connector-${name}`, folder, block }, settings),
  )
}
const requiredOf = (tool: ConnectorTool | undefined): unknown =>
  (tool?.input as { required?: string[] }).required

// @obligation AC-1801
void test('AC-1801: a Twilio tool whose account is fixed no longer asks the flow for it', () => {
  const tools = builtOf('twilio', { account: 'AC0123456789abcdef0123456789abcdef' })
  assert.deepEqual(requiredOf(tools['twilio/send-sms']), ['To', 'From', 'Body'])
  assert.deepEqual(requiredOf(tools['twilio/list-messages']), [])
  assert.deepEqual(requiredOf(tools['twilio/get-message']), ['Sid'])
})

// @obligation AC-1802
void test('AC-1802: S3 Bucket and WhatsApp phone_number_id are also left out of required', () => {
  const s3 = builtOf('s3', { account: 'my-bucket' })
  for (const tool of Object.values(s3))
    assert.equal((requiredOf(tool) as string[]).includes('Bucket'), false)
  const whatsapp = builtOf('whatsapp', { account: '1234567890' })
  for (const tool of Object.values(whatsapp))
    assert.equal((requiredOf(tool) as string[]).includes('phone_number_id'), false)
})

// @obligation AC-1803
void test('AC-1803: a GoHighLevel connection whose account is not a real location id fails the build', () => {
  const block = metadataOf('connector-gohighlevel')
  requireAccount(block, 'crm', { account: 'abc123LocationId' })
  requireAccount(block, 'crm', {})
  assert.throws(() => {
    requireAccount(block, 'crm', { account: '<location id>' })
  }, /has an account that is not a plain vendor id/u)
  assert.throws(() => {
    requireAccount(block, 'crm', { account: '' })
  }, /needs account/u)
})

// @obligation AC-1804
void test('AC-1804: an environments-file refusal keeps its own code and next step under release --ci', () => {
  const refusal = new EnvironmentsRefusal('environments_invalid', 'The file is bad.', 'Fix it.')
  const line = JSON.parse(ciRefusalLine(refusal)) as Record<string, unknown>
  assert.equal(line.ok, false)
  assert.equal(line.code, 'environments_invalid')
  assert.equal(line.next_step, 'Fix it.')
  assert.equal(
    (JSON.parse(ciRefusalLine(new Error('x'))) as { code: string }).code,
    'release-sign-failed',
  )
})

const issuer = {
  issuer: env('I'),
  jwks: env('J'),
  kinds: ['user'],
  entries: [],
}
const consoleOf = (extra: Record<string, unknown>): unknown => ({
  issuers: { shop: issuer },
  console: { issuer: 'shop', clientId: env('C'), authorize: env('A'), token: env('T'), ...extra },
})

// @obligation AC-1805
void test('AC-1805: a console sign-in that names no environment or no company is refused at build', () => {
  const both = { environment: env('E'), company: env('CO') }
  assert.equal(compileSignIn(consoleOf(both)).console?.company, 'CO')
  assert.throws(() => compileSignIn(consoleOf({ company: env('CO') })), /without its environment/u)
  assert.throws(() => compileSignIn(consoleOf({ environment: env('E') })), /without its company/u)
})

const tracked = (files: readonly string[]): Git => ({
  commit: () => 'a'.repeat(40),
  dirty: () => false,
  files: () => files,
  authors: () => [],
  remote: () => undefined,
})

// @obligation AC-1806
void test('AC-1806: a release refuses a tracked path under .baori/cases/, naming it and the git rm --cached fix', () => {
  assert.throws(
    () => sourceArchiveOf('/nowhere', tracked(['package-lock.json', '.baori/cases/C-1.yaml'])),
    (error: Error) =>
      error.message.includes('.baori/cases/C-1.yaml') &&
      error.message.includes('git rm --cached .baori/cases/C-1.yaml'),
  )
})
