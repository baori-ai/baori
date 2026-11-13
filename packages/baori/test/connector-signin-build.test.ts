import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { runConfig } from '../src/compile/config/run-config.js'
import { refuses } from './__fixtures__/compile.js'
import { connectionsFile, within } from './config-support.js'
import { installedFiles } from './connectors/package-support.js'

const DOCS = '@baori/connector-docs'
const example = join(import.meta.dirname, '..', '..', 'contract', 'examples', 'connectors')
const sourceBlock = (): Record<string, unknown> =>
  JSON.parse(readFileSync(join(example, 'connector-source.json'), 'utf8')) as Record<
    string,
    unknown
  >

const person = {
  kind: 'person',
  authorize: 'https://accounts.example/auth',
  token: 'https://accounts.example/token',
  scopes: ['files.read'],
  picker: true,
}

void test('FR-20: a person sign-in connection reads its client id, secret and refresh token through env() and compiles its source', () =>
  within(
    {
      ...installedFiles({ [DOCS]: { ...sourceBlock(), signIn: person } }),
      'config/connections.ts': connectionsFile(
        `{ docs: { driver: 'docs', clientId: env('DOCS_CLIENT_ID'), clientSecret: env('DOCS_CLIENT_SECRET'), refreshToken: env('DOCS_REFRESH_TOKEN') } }`,
      ),
    },
    async (root) => {
      const docs = (await runConfig(root)).connections.connections.docs
      assert.ok(docs)
      assert.deepEqual(docs.signIn, person)
      assert.equal(docs.source?.read.tool, 'read-file')
      assert.deepEqual(
        docs.env.map((one) => one.setting),
        ['clientId', 'clientSecret', 'refreshToken'],
      )
      assert.doesNotMatch(JSON.stringify(docs), /DOCS_REFRESH_TOKEN_VALUE/u)
    },
  ))

void test('FR-20: a person sign-in connection refuses a key setting and a plain refresh token', async () => {
  for (const settings of [`key: env('DOCS_TOKEN')`, `refreshToken: 'plain'`]) {
    const files = {
      ...installedFiles({ [DOCS]: { ...sourceBlock(), signIn: person } }),
      'config/connections.ts': connectionsFile(`{ docs: { driver: 'docs', ${settings} } }`),
    }
    await within(files, (root) => refuses(runConfig(root), 'connection-bad-setting'))
  }
})

void test('FR-18: a client credentials package adds the site host the connection names, and refuses another ending', async () => {
  const block = {
    ...sourceBlock(),
    siteHost: '.sharepoint.com',
    signIn: {
      kind: 'client-credentials',
      token: 'https://login.example/{tenant}/token',
      scope: 'all/.default',
    },
    headers: { 'X-Version': '1' },
  }
  const fields = `tenant: env('SP_TENANT'), clientId: env('SP_ID'), clientSecret: env('SP_SECRET')`
  await within(
    {
      ...installedFiles({ [DOCS]: block }),
      'config/connections.ts': connectionsFile(
        `{ docs: { driver: 'docs', ${fields}, site: 'acme.sharepoint.com' } }`,
      ),
    },
    async (root) => {
      const docs = (await runConfig(root)).connections.connections.docs
      assert.ok(docs)
      assert.deepEqual(docs.hosts, ['acme.sharepoint.com', 'api.docs.example'])
      assert.deepEqual(docs.headers, { 'X-Version': '1' })
    },
  )
  for (const site of [`site: 'evil.example'`, '']) {
    const files = {
      ...installedFiles({ [DOCS]: block }),
      'config/connections.ts': connectionsFile(
        `{ docs: { driver: 'docs', ${fields}${site ? `, ${site}` : ''} } }`,
      ),
    }
    await within(files, (root) => refuses(runConfig(root), 'connection-bad-setting'))
  }
})
