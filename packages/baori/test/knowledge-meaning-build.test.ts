import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { main } from '../src/cli/main.js'
import { BuildError } from '../src/errors/BuildError.js'
import { checkMeaning } from '../src/store/knowledge-meaning.js'
import type { StorageDriver } from '../src/store/storage-drivers.js'
import { pinnedPlan } from './__fixtures__/knowledge-support.js'
import { keep } from './cli-support.js'

const fixtures = fileURLToPath(new URL('./__fixtures__/', import.meta.url))

const sentence =
  'policies is pinned to the embedding model openai:text-embedding-3-small, but no installed ' +
  'storage driver declares meaning search. Add a storage driver that declares meaning, or remove ' +
  'embedding to search by words only.'

const driver = (meaning: boolean): StorageDriver => ({
  package: '@baori/knowledge-postgres',
  driver: 'postgres',
  kind: 'knowledge',
  wire: 1,
  durable: true,
  abilities: { words: true, meaning },
})

const pinned = [{ plan: pinnedPlan({ embedding: 'openai:text-embedding-3-small' }) }]

const files: Readonly<Record<string, string>> = {
  'package.json': '{ "name": "asks", "private": true, "type": "module" }\n',
  'config/models.ts':
    "import { defineModels } from '../../../../src/index.js'\n\nexport const m = defineModels({ cheap: ['anthropic:claude-haiku-4-5-20251001'] })\n",
  'app/support/knowledge/Policies.ts':
    "import { Knowledge } from '../../../../../../src/index.js'\n\n" +
    'export class Policies extends Knowledge {\n' +
    "  override readonly key = 'policies'\n" +
    "  override readonly purpose = 'Answers from what the shop wrote down.'\n" +
    "  override readonly from = ['knowledge/policies']\n" +
    "  override readonly embedding = 'openai:text-embedding-3-small'\n}\n",
  'app/support/agents/asks/Asks.ts':
    "import { z } from 'zod'\n\n" +
    "import { Agent, type AgentFlow } from '../../../../../../../src/index.js'\n" +
    "import { Policies } from '../../knowledge/Policies.js'\n\n" +
    'export default class Asks extends Agent {\n' +
    '  override readonly input = z.strictObject({ question: z.string() })\n' +
    '  override readonly output = z.object({ said: z.string() })\n\n' +
    '  override flow(): AgentFlow {\n' +
    '    return this.search(Policies)\n      .for((c) => c.input.question)\n' +
    "      .output(() => ({ said: 'ok' }))\n  }\n}\n",
  'app/support/agents/asks/agent.yaml':
    'name: asks\nversion: 1.0.0\njob: Answer from the written policies.\nrisk: low\nknowledge: [policies:read]\n',
}

// @obligation AC-40
void test('an embedding-pinned set with no meaning driver is refused at build', async () => {
  const root = mkdtempSync(join(fixtures, 'tmp-'))
  try {
    for (const [name, text] of Object.entries(files)) {
      mkdirSync(dirname(join(root, name)), { recursive: true })
      writeFileSync(join(root, name), text)
    }
    writeFileSync(join(root, '.gitignore'), '.baori/\n.env\n')
    const io = keep(root)
    assert.equal(await main(['build'], io), 1)
    assert.ok(io.errors.join('\n').includes(sentence), io.errors.join('\n'))
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

void test('the refusal names the set, the model and the fix, with the code', () => {
  assert.throws(
    () => {
      checkMeaning(pinned, [driver(false)])
    },
    (error: unknown) =>
      error instanceof BuildError &&
      error.code === 'embedding-meaning-undeclared' &&
      error.message === sentence,
  )
})

void test('an embedding-pinned set passes when a knowledge driver declares meaning', () => {
  assert.doesNotThrow(() => {
    checkMeaning(pinned, [driver(true)])
  })
})

void test('a set with no embedding passes with no storage driver at all', () => {
  assert.doesNotThrow(() => {
    checkMeaning([{ plan: pinnedPlan({}) }], [])
  })
})
