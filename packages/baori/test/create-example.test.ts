import assert from 'node:assert/strict'
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { before, mock, test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { createCommand, createFlagsOf } from '../src/cli/create/create-command.js'
import { CreateRefusal } from '../src/create/errors.js'
import { shippedExamples } from '../src/create/example/examples.js'
import { keep } from './cli-support.js'
import { scratch, seams, tree } from './create/create-support.js'

const names = [
  'acme-shop',
  'ask-the-handbook',
  'lead-follow-up',
  'meeting-follow-up',
  'support-triage',
]
const script = fileURLToPath(new URL('../scripts/ship-examples.mjs', import.meta.url))
const repo = fileURLToPath(new URL('../../../', import.meta.url))

/** The examples the prepack step would ship; the ones not written yet are left out of a local copy. */
before(async () => {
  const present = names.filter((name) => existsSync(join(repo, 'examples', name, 'agents')))
  const ship = (await import(script)) as { shipExamples: (names: string[]) => void }
  ship.shipExamples(present)
})

const run = (args: string[], cwd: string): Promise<number> =>
  createCommand(createFlagsOf(args), keep(cwd), seams())

const refusal = async (args: string[], cwd: string): Promise<CreateRefusal> => {
  try {
    await run(args, cwd)
  } catch (error) {
    assert.ok(error instanceof CreateRefusal)
    return error
  }
  throw new Error('create did not refuse')
}

void test('create --example copies the shipped example under agents', async () => {
  // @obligation AC-29
  const dir = scratch()
  const fetched = mock.method(globalThis, 'fetch', () => {
    throw new Error('a network call')
  })
  try {
    assert.equal(await run(['shop', '--example', 'support-triage'], dir.root), 0)
    const files = Object.keys(tree(join(dir.root, 'shop')))
    assert.ok(files.includes('agents/baori.config.ts'))
    assert.ok(files.includes('.gitignore'))
    const unwanted =
      /(?:^|\/)(?:node_modules|\.baori|tests|storage)\/|(?:^|\/)\.env$|\.tsbuildinfo$/u
    assert.deepEqual(
      files.filter((file) => unwanted.test(file)),
      [],
    )
    const pkg = JSON.parse(readFileSync(join(dir.root, 'shop/agents/package.json'), 'utf8')) as {
      dependencies: Record<string, string>
    }
    assert.notEqual(pkg.dependencies.baori, '*')
    assert.equal(fetched.mock.callCount(), 0)
  } finally {
    fetched.mock.restore()
    dir.drop()
  }
})

void test('an unknown example lists the shipped ones', async () => {
  // @obligation AC-30
  const dir = scratch()
  try {
    const refused = await refusal(['shop', '--example', 'nope'], dir.root)
    assert.equal(
      refused.message,
      `There is no example named nope. The examples are: ${shippedExamples().join(', ')}.`,
    )
    assert.deepEqual(shippedExamples(), [...shippedExamples()].sort())
    assert.equal(existsSync(join(dir.root, 'shop')), false)
  } finally {
    dir.drop()
  }
})

void test('a non-empty folder or both flags is refused and nothing changes', async () => {
  // @obligation AC-31
  const dir = scratch()
  try {
    const full = join(dir.root, 'full')
    mkdirSync(full)
    writeFileSync(join(full, 'notes.txt'), 'mine')
    const before = tree(dir.root)
    const busy = await refusal([full, '--example', 'support-triage'], dir.root)
    assert.equal(busy.message, `${full} is not empty. Pick a new folder; nothing was changed.`)
    const both = await refusal(['x', '--example', 'support-triage', '--draft', 'd.json'], dir.root)
    assert.equal(both.message, 'baori create takes --example <name> or --draft <file>, not both')
    assert.deepEqual(tree(dir.root), before)
  } finally {
    dir.drop()
  }
})

void test('an empty existing folder takes the example and the folder argument may be left out', async () => {
  const dir = scratch()
  try {
    assert.equal(await run(['--example', 'support-triage'], dir.root), 0)
    assert.ok(existsSync(join(dir.root, 'agents/package.json')))
  } finally {
    dir.drop()
  }
})
