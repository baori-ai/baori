import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkConnector, checkUsage, type Connections } from '@baori/contract'

import { writeConfigFiles } from '../src/cli/build/config-files.js'
import { runConfig } from '../src/compile/config/run-config.js'
import type { ConnectorPackage } from '../src/connectors/package/registry.js'
import { BuildError } from '../src/errors/BuildError.js'
import { compileUsage, homeProblem } from '../src/usage/define-usage.js'
import { usageCodes } from '../src/usage/errors.js'
import { connectionsFile, within } from './config-support.js'

const packages = join(import.meta.dirname, '../..')

const blockOf = (folder: string): ConnectorPackage => {
  const manifest = JSON.parse(readFileSync(join(packages, folder, 'package.json'), 'utf8')) as {
    name: string
    baori: unknown
  }
  const checked = checkConnector(manifest.baori)
  assert.ok(checked.ok, `${folder} passes the connector contract`)
  return { name: manifest.name, folder, block: checked.value }
}

const s3 = blockOf('connector-s3')
const drive = blockOf('connector-google-drive')

const connections = (): Connections => ({
  format: 1,
  connections: {
    docs: { driver: 'http', settings: {}, env: [], hosts: ['docs.example'] },
    files: { driver: 's3', settings: {}, env: [] },
    shared: { driver: 'google-drive', settings: {}, env: [] },
  },
})

const built = async (files: Record<string, string>): Promise<string> =>
  within(
    {
      'config/connections.ts': connectionsFile(
        "{ docs: { driver: 'http', hosts: ['docs.example'] } }",
      ),
      ...files,
    },
    async (root) => {
      const compiled = await runConfig(root)
      writeConfigFiles(root, compiled)
      return readFileSync(join(root, '.baori/usage.json'), 'utf8')
    },
  )

const refusedWith = async (code: string, files: Record<string, string>): Promise<string> => {
  const error: unknown = await built(files).then(
    () => undefined,
    (thrown: unknown) => thrown,
  )
  assert.ok(error instanceof BuildError)
  assert.equal(error.code, code)
  return error.message
}

// @obligation AC-22
void test('AC-22: the run database is the default home', async () => {
  const usage = checkUsage(JSON.parse(await built({})) as unknown)
  assert.ok(usage.ok)
  assert.deepEqual(usage.value.memory, { home: 'run-database' })
  assert.deepEqual(usage.value.knowledge, {})
  const named = await built({
    'config/knowledge.ts':
      "import { defineKnowledgeHomes } from 'BAORI'\n\nexport const k = defineKnowledgeHomes({ playbooks: { home: 'run-database' } })\n",
  })
  assert.deepEqual((JSON.parse(named) as { knowledge: unknown }).knowledge, {
    playbooks: { home: 'run-database' },
  })
})

// @obligation AC-23
void test('AC-23: a home must offer store, list and update', async () => {
  const chosen = compileUsage(
    {
      knowledge: {
        policies: { home: 'files', folder: 'knowledge/policies' },
        faq: { home: 'shared' },
      },
    },
    connections(),
    [s3, drive],
  )
  assert.deepEqual(chosen.knowledge, {
    faq: { home: 'shared' },
    policies: { home: 'files', folder: 'knowledge/policies' },
  })
  assert.throws(
    () => compileUsage({ knowledge: { policies: { home: 'docs' } } }, connections(), [s3, drive]),
    (error: unknown) =>
      error instanceof BuildError &&
      (error.code as string) === 'usage-no-document-home' &&
      error.message.includes('connection docs') &&
      error.message.includes('Name a connection whose connector declares documentHome'),
  )
  assert.throws(
    () => compileUsage({ knowledge: { policies: { home: 'missing' } } }, connections(), [s3]),
    (error: unknown) =>
      error instanceof BuildError &&
      (error.code as string) === 'usage-unknown-connection' &&
      error.message.includes('The connections are: docs, files, shared'),
  )
  const message = await refusedWith('usage-unknown-connection', {
    'config/knowledge.ts':
      "import { defineKnowledgeHomes } from 'BAORI'\n\nexport const k = defineKnowledgeHomes({ policies: { home: 'missing' } })\n",
  })
  assert.match(message, /write home: 'run-database'/u)
  await refusedWith('usage-no-document-home', {
    'config/knowledge.ts':
      "import { defineKnowledgeHomes } from 'BAORI'\n\nexport const k = defineKnowledgeHomes({ policies: { home: 'docs' } })\n",
  })
  assert.throws(
    () => compileUsage({ knowledge: { policies: { home: 3 } } }, connections()),
    (error: unknown) =>
      error instanceof BuildError && (error.code as string) === 'usage-unknown-connection',
  )
  assert.throws(
    () => compileUsage({ knowledge: { policies: 'files' } }, connections()),
    (error: unknown) =>
      error instanceof BuildError && (error.code as string) === 'usage-unknown-connection',
  )
})

// @obligation AC-23
void test('AC-23: a package whose documentHome names the wrong tools is no home', () => {
  const home = s3.block.documentHome
  assert.ok(home)
  const changed = (change: Partial<typeof home> & { ifMatch?: string; updateTool?: string }) => ({
    ...s3.block,
    documentHome: {
      ...home,
      ...(change.store !== undefined && { store: change.store }),
      ...(change.list !== undefined && { list: change.list }),
      update: {
        tool: change.updateTool ?? home.update.tool,
        ifMatch: change.ifMatch ?? home.update.ifMatch,
      },
    },
  })
  assert.equal(homeProblem(s3.block), undefined)
  const bare = structuredClone(s3.block)
  Reflect.deleteProperty(bare, 'documentHome')
  assert.match(homeProblem(bare) ?? '', /no documentHome/u)
  assert.match(homeProblem(changed({ store: 'list-objects' })) ?? '', /store tool/u)
  assert.match(homeProblem(changed({ list: 'put-object' })) ?? '', /list tool/u)
  assert.match(
    homeProblem(changed({ updateTool: 'get-object' })) ?? '',
    /update tool get-object is not a write tool/u,
  )
  assert.match(homeProblem(changed({ ifMatch: 'nowhere' })) ?? '', /no nowhere field/u)
})

// @obligation AC-24
void test('AC-24: memory stays in the run database', async () => {
  assert.deepEqual(compileUsage({ memory: { home: 'run-database' } }, connections()).memory, {
    home: 'run-database',
  })
  const message = await refusedWith('usage-memory-home', {
    'config/memory.ts':
      "import { defineMemoryHomes } from 'BAORI'\n\nexport const m = defineMemoryHomes({ home: 'docs' })\n",
  })
  assert.match(message, /memory lives in the run database only/u)
  assert.throws(
    () => compileUsage({ memory: 'files' }, connections()),
    (error: unknown) =>
      error instanceof BuildError && (error.code as string) === 'usage-memory-home',
  )
  assert.deepEqual(
    [...usageCodes],
    ['usage-unknown-connection', 'usage-no-document-home', 'usage-memory-home'],
  )
})

// @obligation AC-28
void test('AC-28: S3 and Google Drive declare documentHome', () => {
  assert.deepEqual(s3.block.documentHome, {
    store: 'put-object',
    list: 'list-objects',
    update: { tool: 'put-object', ifMatch: 'etag' },
  })
  assert.deepEqual(drive.block.documentHome, {
    store: 'create-file',
    list: 'list-files',
    update: { tool: 'update-file', ifMatch: 'version' },
  })
  assert.equal(homeProblem(drive.block), undefined)
})
