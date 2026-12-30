import assert from 'node:assert/strict'
import { existsSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { before, mock, test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { createCommand, createFlagsOf } from '../src/cli/create/create-command.js'
import { CreateRefusal } from '../src/create/errors.js'
import { copyExample, shippedExamples } from '../src/create/example/examples.js'
import { keep, type Kept } from './cli-support.js'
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

// @obligation AC-29
void test('create --example copies the shipped example under agents', async () => {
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

// @obligation AC-30
void test('an unknown example lists the shipped ones', async () => {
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

// @obligation AC-31
void test('a non-empty folder or both flags is refused and nothing changes', async () => {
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

/** Runs baori create and keeps what it printed. */
const started = async (args: string[], cwd: string): Promise<{ io: Kept; code: number }> => {
  const io = keep(cwd)
  return { io, code: await createCommand(createFlagsOf(args), io, seams()) }
}

void test('AC-56: in an empty folder it makes support-triage, says why first and ends with the next commands', async () => {
  const dir = scratch()
  try {
    const { io, code } = await started(['--starter'], dir.root)
    assert.equal(code, 0)
    assert.deepEqual(readdirSync(dir.root), ['support-triage'])
    assert.ok(existsSync(join(dir.root, 'support-triage/agents/baori.config.ts')))
    const [first = ''] = io.lines
    assert.match(first, /^No description was given, so this uses the support-triage example/)
    for (const name of shippedExamples()) assert.ok(first.includes(name), name)
    assert.match(first, /-- --example <name>.*-- --draft <file>/)
    assert.match(
      io.lines.at(-1) ?? '',
      /^Next: cd support-triage\/agents, run npm install, then npx baori dev /,
    )
  } finally {
    dir.drop()
  }
})

void test('AC-56: a named folder gets the example, and AC-60 one that holds files is refused and untouched', async () => {
  const dir = scratch()
  try {
    assert.equal((await started(['my-app', '--starter'], dir.root)).code, 0)
    assert.ok(existsSync(join(dir.root, 'my-app/agents/baori.config.ts')))
    for (const [folder, args] of [
      ['taken', ['taken', '--starter']],
      ['support-triage', ['--starter']],
      ['other', ['other', '--example', 'acme-shop']],
    ] as const) {
      mkdirSync(join(dir.root, folder))
      writeFileSync(join(dir.root, folder, 'mine.txt'), 'mine')
      await assert.rejects(started([...args], dir.root), { code: 'create_folder_not_empty' })
      assert.deepEqual(tree(join(dir.root, folder)), { 'mine.txt': 'mine' })
    }
  } finally {
    dir.drop()
  }
})

void test('AC-58: an earlier Baori project only gets its bundle file, from inside it or by its name', async () => {
  const dir = scratch()
  try {
    for (const [name, at] of [
      ['one', '.'],
      ['two', 'agents'],
    ] as const) {
      const project = join(dir.root, name)
      mkdirSync(join(project, at), { recursive: true })
      writeFileSync(join(project, at, 'baori.config.ts'), 'export default {}\n')
      const inside = name === 'one'
      const { io, code } = await started(
        inside ? ['--starter'] : [name, '--starter'],
        inside ? project : dir.root,
      )
      assert.equal(code, 0)
      assert.match(io.lines[0] ?? '', /^Added \.paqad\/configs\/bundle\.yaml to the Baori project/)
      assert.equal(Object.keys(tree(project)).length, 2)
    }
  } finally {
    dir.drop()
  }
})

void test('AC-57: baori create with no flag still refuses, with the example command and every example', async () => {
  const dir = scratch()
  try {
    await assert.rejects(started([], dir.root), (error: Error) => {
      assert.match(error.message, /baori create my-app --example support-triage/)
      for (const name of shippedExamples()) assert.ok(error.message.includes(name), name)
      return true
    })
    assert.deepEqual(readdirSync(dir.root), [])
  } finally {
    dir.drop()
  }
})

// @obligation AC-10
void test('AC-10: a build that holds no example files still names every example it refuses for', async () => {
  const dir = scratch()
  try {
    const nowhere = join(dir.root, 'no-examples')
    const names = shippedExamples(nowhere)
    const ship = (await import(script)) as { examples: string[] }
    assert.deepEqual(names, ship.examples)
    await assert.rejects(copyExample('nope', join(dir.root, 'a'), nowhere), {
      message: `There is no example named nope. The examples are: ${names.join(', ')}.`,
    })
    await assert.rejects(copyExample('support-triage', join(dir.root, 'b'), nowhere), {
      code: 'create_example_unknown',
      message:
        'This build of Baori does not hold the files of support-triage. Use a released baori, or run node packages/baori/scripts/ship-examples.mjs in your clone, then run baori create again.',
    })
    assert.deepEqual(readdirSync(dir.root), [])
  } finally {
    dir.drop()
  }
})
