import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { test } from 'node:test'

import type { Plan } from '@baori/contract'

import { checkConnections } from '../src/project/connections.js'
import { loadProject, type Project } from '../src/project/load-project.js'
import { refuses } from './__fixtures__/compile.js'

const BAORI = "import { Tool } from 'baori'\n"
const tool = (name: string): string => `${BAORI}export class ${name} extends Tool {}\n`

async function load(files: Readonly<Record<string, string>>): Promise<Project> {
  const root = mkdtempSync(join(tmpdir(), 'tool-index-'))
  mkdirSync(join(root, 'app'))
  try {
    for (const [file, text] of Object.entries(files)) {
      mkdirSync(dirname(join(root, file)), { recursive: true })
      writeFileSync(join(root, file), text)
    }
    return await loadProject(root)
  } finally {
    rmSync(root, { recursive: true })
  }
}

const keysOf = async (files: Readonly<Record<string, string>>): Promise<string[]> =>
  [...(await load(files)).toolFiles].sort()

const clashes = (files: Readonly<Record<string, string>>): Promise<string> =>
  refuses(load(files), 'tool-clash')

const A = 'app/support/tools/'
const B = 'app/finance/tools/'

void test('two helper classes of one name in two tool files are no clash', async () => {
  const helper = 'export class NotFound extends Error {}\n'
  const keys = await keysOf({ [`${A}a.ts`]: helper, [`${B}b.ts`]: helper })
  assert.deepEqual(keys, ['not-found'])
})

const twoFilesNoClash: readonly (readonly [string, string, readonly string[]])[] = [
  [
    'a private concrete base',
    `${BAORI}class Base extends Tool {}\nexport class Lookup extends Base {}\n`,
    ['base', 'lookup'],
  ],
  [
    'a class in a factory',
    `${BAORI}export function make() { class Inner extends Tool {}\n return Inner }\n`,
    ['inner'],
  ],
  ['a declared class', `${BAORI}declare class Shim extends Tool {}\n`, ['shim']],
  [
    'a third party Tool',
    "import { Tool } from '@acme/kit/tools'\nexport class Search extends Tool {}\n",
    ['search'],
  ],
  [
    'an own lib Tool',
    "import { Tool } from '../../lib/Tool.js'\nexport class Helper extends Tool {}\n",
    ['helper'],
  ],
  [
    'an own Tool of a namespace',
    "import * as k from '../../lib/k.js'\nexport class H extends k.Tool {}\n",
    ['h'],
  ],
  ['no import at all', 'export class H extends Tool {}\n', ['h']],
  ['class text in a comment', '// class Old extends Tool {}\nexport const a = 1\n', []],
  ['class text in a string', "export const a = 'class Old extends Tool {}'\n", []],
  ['class text in a template', 'export const a = `class Old extends Tool {}`\n', []],
  ['class text in a regular expression', 'export const a = /class Old extends Tool {}/\n', []],
  [
    'class text in a nested template',
    'export const g = (c: boolean) => `${c ? `class Gen extends Tool {}` : ""}`\n',
    [],
  ],
  [
    'a string after a regular expression',
    'export function f(s: string) { return /"/.test(s) ? "class Gen extends Tool {" : "" }\n',
    [],
  ],
  [
    'a fake import in a string',
    'const doc = "import { Tool as Oops } from \'baori\'"\nexport class H extends Oops {}\nexport { doc }\n',
    ['h'],
  ],
  ['an abstract base', `${BAORI}export abstract class Base extends Tool {}\n`, []],
  [
    'a private class beside a re-export',
    `${BAORI}class Helper extends Tool {}\nexport { Helper } from './other.js'\n`,
    ['helper'],
  ],
  [
    'a private class after a line ending in export',
    `${BAORI}const k = opts.export\nclass Helper extends Tool {}\n`,
    ['helper'],
  ],
]

for (const [what, text, keys] of twoFilesNoClash) {
  void test(`${what} in two tool files is no clash`, async () => {
    assert.deepEqual(await keysOf({ [`${A}a.ts`]: text, [`${B}b.ts`]: text }), keys)
  })
}

void test('a tool beside its test file gives one key and no clash', async () => {
  const files = { [`${A}A.ts`]: tool('A'), [`${A}A.test.ts`]: tool('A') }
  assert.deepEqual(await keysOf(files), ['a'])
})

void test('a tool beside its spec file gives one key and no clash', async () => {
  const files = { [`${A}A.ts`]: tool('A'), [`${A}A.spec.ts`]: tool('A') }
  assert.deepEqual(await keysOf(files), ['a'])
})

void test('a tool beside its declaration file gives one key and no clash', async () => {
  const files = { [`${A}A.ts`]: tool('A'), [`${A}A.d.ts`]: tool('A') }
  assert.deepEqual(await keysOf(files), ['a'])
})

void test('tools of one name through a shared base do not clash, as NFR-5 accepts', async () => {
  const shared = "import { Base } from '../../lib/Base.js'\nexport class Lookup extends Base {}\n"
  const keys = await keysOf({
    'app/lib/Base.ts': `${BAORI}export abstract class Base extends Tool {}\n`,
    [`${A}Lookup.ts`]: shared,
    [`${B}Lookup.ts`]: shared,
  })
  assert.deepEqual(keys, ['lookup'])
})

void test('a sure key against a loose key of one name is no clash', async () => {
  const keys = await keysOf({
    [`${A}Lookup.ts`]: tool('Lookup'),
    [`${B}Lookup.ts`]: 'export class Lookup extends Error {}\n',
  })
  assert.deepEqual(keys, ['lookup'])
})

void test('two sure tools clash, generic or plain', async () => {
  const generic = `${BAORI}export class Lookup<T> extends Tool<T> {}\n`
  const message = await clashes({ [`${A}Lookup.ts`]: generic, [`${B}Lookup.ts`]: tool('Lookup') })
  assert.match(
    message,
    /^Two tools are named lookup: app\/finance\/tools\/Lookup\.ts and app\/support/,
  )
})

void test('two sure tools in the one key from different file names clash', async () => {
  const message = await clashes({ [`${A}a.ts`]: tool('LookUp'), [`${B}b.ts`]: tool('LookUp') })
  assert.match(message, /^Two tools are named look-up: /)
})

void test('two sure tools with a combining mark in the name clash', async () => {
  const hindi = '\u0916\u094B\u091C'
  const message = await clashes({ [`${A}a.ts`]: tool(hindi), [`${B}b.ts`]: tool(hindi) })
  assert.match(message, new RegExp(`^Two tools are named ${hindi}: `, 'u'))
})

void test('the tool index follows the sorted path order, not the listing order', async () => {
  const project = await load({
    'app/tools/Zed.ts': tool('Zed'),
    [`${A}Alpha.ts`]: tool('Alpha'),
    [`${B}Mid.ts`]: tool('Mid'),
  })
  assert.deepEqual([...project.toolFiles], ['mid', 'alpha', 'zed'])
})

void test('of two clashes the first in sorted path order is the one reported', async () => {
  const message = await clashes({
    'app/tools/Zed.ts': tool('Zed'),
    'app/zebra/tools/Zed.ts': tool('Zed'),
    [`${A}Alpha.ts`]: tool('Alpha'),
    [`${B}Alpha.ts`]: tool('Alpha'),
  })
  assert.match(message, /^Two tools are named alpha: /)
})

const NAMELESS: readonly (readonly [string, string])[] = [
  ['a default export', `${BAORI}export default class extends Tool {}\n`],
  ['a wrapper call', `${BAORI}export const Lookup = make(class extends Tool {})\n`],
]

for (const [what, text] of NAMELESS) {
  void test(`a nameless class of ${what} in two files of one name is no clash`, async () => {
    const keys = await keysOf({ [`${A}Lookup.ts`]: text, [`${B}Lookup.ts`]: text })
    assert.deepEqual(keys, ['lookup'])
  })

  void test(`a nameless class of ${what} against a sure tool is no clash`, async () => {
    const keys = await keysOf({ [`${A}Lookup.ts`]: text, [`${B}Lookup.ts`]: tool('Lookup') })
    assert.deepEqual(keys, ['lookup'])
  })

  void test(`a connection naming the nameless class of ${what} does not stop`, async () => {
    await listedIn({ [`${A}Lookup.ts`]: text }, 'lookup')
  })
}

void test('a connection naming the constant of a nameless class does not stop', async () => {
  const text = `${BAORI}export const Find = make(class extends Tool {})\n`
  await listedIn({ [`${A}Lookup.ts`]: text }, 'find')
})

void test('a connection naming a file with no class at all is still refused', async () => {
  const text = 'export const Lookup = 1\n'
  await refuses(listedIn({ [`${A}Lookup.ts`]: text }, 'lookup'), 'connection-tool')
})

const plan = { plan: 1, agent: 'a', version: '1.0.0', steps: [] } as unknown as Plan
const connected = (project: Project, name: string): Project => ({
  ...project,
  config: { connections: { shop: { tools: [name], hosts: ['api.shop.example'] } } },
})

const listedIn = async (files: Readonly<Record<string, string>>, name: string): Promise<void> => {
  const project = connected(await load(files), name)
  await Promise.resolve().then(() => {
    checkConnections(project, plan)
  })
}

const noConnectionStop: readonly (readonly [string, string, string])[] = [
  [
    'a namespace base',
    "import * as lib from '../../lib/Base.js'\nexport class Lookup extends lib.Base {}\n",
    'lookup',
  ],
  [
    'a mixin constant',
    `${BAORI}const Base = mix(Tool)\nexport class Lookup extends Base {}\n`,
    'lookup',
  ],
  [
    'a default import member',
    "import kit from 'kit'\nexport class Lookup extends kit.Base {}\n",
    'lookup',
  ],
  [
    'a require',
    "const { Tool: Base } = require('baori')\nexport class Lookup extends Base {}\n",
    'lookup',
  ],
  [
    'an import equals',
    "import Base = require('./b')\nexport class Lookup extends Base {}\n",
    'lookup',
  ],
  ['a class beside a sure tool', `${tool('A1')}export class B1 extends mix(Tool) {}\n`, 'b1'],
  [
    'an import after an interface',
    `export interface In { a: string }\n${tool('Lookup')}`,
    'lookup',
  ],
  [
    'a tick in a regular expression',
    `${BAORI}const f = (s: string) => /\`/.test(s)\nexport class Lookup extends Tool {}\nexport const q = \`x\`\nexport { f }\n`,
    'lookup',
  ],
  [
    'a comment opener in a regular expression',
    `${BAORI}function f(s: string) { return /[/*]/.test(s) }\nexport class Lookup extends Tool {}\nexport { f }\n`,
    'lookup',
  ],
  ['a helper class', `${tool('Lookup')}class Oops extends Error {}\n`, 'oops'],
  [
    'a listed class after a line ending in abstract',
    `${BAORI}const k = opts.abstract\nclass Lookup extends Tool {}\nexport { Lookup }\n`,
    'lookup',
  ],
  ['a name with a combining mark', tool('\u0916\u094B\u091C'), '\u0916\u094B\u091C'],
]

for (const [what, text, name] of noConnectionStop) {
  void test(`a connection naming the class of ${what} does not stop`, async () => {
    await listedIn({ [`${A}Thing.ts`]: text }, name)
  })
}

void test('a connection naming no class at all is still refused', async () => {
  await refuses(listedIn({ [`${A}Lookup.ts`]: tool('Lookup') }, 'gone'), 'connection-tool')
})

void test('a connection naming a class with no base is still refused', async () => {
  await refuses(listedIn({ [`${A}a.ts`]: 'export class Plain {}\n' }, 'plain'), 'connection-tool')
})

void test('INV-6: a tool file that throws at its top level is only read', async () => {
  const text = `${BAORI}throw new Error('imported')\nexport class Lookup<T> extends Tool<T> {}\n`
  assert.deepEqual(await keysOf({ [`${A}Lookup.ts`]: text }), ['lookup'])
})

void test('INV-6: a base file is neither imported nor read', async () => {
  const text = "import { Base } from '/dev/zero'\nexport class Lookup extends Base {}\n"
  assert.deepEqual(await keysOf({ [`${A}Lookup.ts`]: text }), ['lookup'])
})
