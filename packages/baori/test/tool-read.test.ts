import assert from 'node:assert/strict'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { readToolFile } from '../src/project/tool-classes.js'
import { BAORI, read } from './__fixtures__/tool-read.js'

const SOURCE = fileURLToPath(new URL('../src/index.js', import.meta.url))
const TS_SOURCE = SOURCE.replace(/\.js$/, '.ts')

const sure: readonly (readonly [string, string])[] = [
  ['an exported class', `${BAORI}export class Lookup extends Tool {}\n`],
  ['a default export', `${BAORI}export default class Lookup extends Tool {}\n`],
  ['an export list', `${BAORI}class Lookup extends Tool {}\nexport { Lookup }\n`],
  [
    'an export list with a new name',
    `${BAORI}class Lookup extends Tool {}\nexport { Lookup as L }\n`,
  ],
  ['a later default export', `${BAORI}class Lookup extends Tool {}\nexport default Lookup\n`],
  ['generics on the class', `${BAORI}export class Lookup<T> extends Tool<T> {}\n`],
  [
    'nested generics',
    `${BAORI}export class Lookup<T extends Map<string, Set<T>>> extends Tool {}\n`,
  ],
  [
    'an arrow in the generics',
    `${BAORI}export class Lookup<T extends () => void> extends Tool {}\n`,
  ],
  ['a brace in the generics', `${BAORI}export class Lookup<T extends { a: 1 }> extends Tool {}\n`],
  ['a brace in the base generics', `${BAORI}export class Lookup extends Tool<{ a: 1 }> {}\n`],
  ['an alias', "import { Tool as T } from 'baori'\nexport class Lookup extends T {}\n"],
  ['a namespace import', "import * as b from 'baori'\nexport class Lookup extends b.Tool {}\n"],
  [
    'a default and a name',
    "import x, { Tool } from 'baori'\nexport class Lookup extends Tool {}\n",
  ],
  [
    'a type beside it',
    "import { type In, Tool } from 'baori'\nexport class Lookup extends Tool {}\n",
  ],
  ['no spaces', "import{Tool}from'baori'\nexport class Lookup extends Tool{}\n"],
  ['several lines', `${BAORI}export class Lookup\n  extends Tool\n  implements Thing {}\n`],
  ['comments in the head', `${BAORI}export class Lookup /* a */ extends /* b */ Tool {}\n`],
  ['a decorator', `${BAORI}@mark\nexport class Lookup extends Tool {}\n`],
  [
    'an import after other code',
    `export interface In { a: string }\n${BAORI}export class Lookup extends Tool {}\n`,
  ],
  [
    'the framework source by path',
    `import { Tool } from '${SOURCE}'\nexport class Lookup extends Tool {}\n`,
  ],
  [
    'the framework source by its ts path',
    `import { Tool } from '${TS_SOURCE}'\nexport class Lookup extends Tool {}\n`,
  ],
  ...['opts.abstract', 'notabstract', 'opts.declare', 'undeclare'].map(
    (tail): readonly [string, string] => [
      `a line before that ends in ${tail}`,
      `${BAORI}const k = ${tail}\nclass Lookup extends Tool {}\nexport { Lookup }\n`,
    ],
  ),
  ['a word like from', `${BAORI}class Lookup extends Tool {}\nexport { Lookup }\nfromage()\n`],
  [
    'long generics inside the head window',
    `${BAORI}export class Lookup<T extends ${'A|'.repeat(500)}B> extends Tool {}\n`,
  ],
]

for (const [what, text] of sure) {
  void test(`sure key: ${what}`, () => {
    assert.deepEqual(read(text), { sure: ['lookup'], loose: [] })
  })
}

void test('sure key: a non-ASCII class name', () => {
  assert.deepEqual(read(`${BAORI}export class Überweisung extends Tool {}\n`).sure, ['überweisung'])
})

const names: readonly (readonly [string, string])[] = [
  ['\u0916\u094B\u091C', '\u0916\u094B\u091C'],
  ['\u0E04\u0E49\u0E19\u0E2B\u0E32', '\u0E04\u0E49\u0E19\u0E2B\u0E32'],
  ['Cafe\u0301', 'cafe\u0301'],
  ['A\u200Db', 'a\u200Db'],
  ['A\u200Cb', 'a\u200Cb'],
  ['\u2167', '\u2177'],
  ['$Lookup', '$lookup'],
  ['Look$up', 'look$up'],
  ['_Lookup', 'lookup'],
]

for (const [name, key] of names) {
  void test(`sure key: the class name ${name} is read whole`, () => {
    const text = `${BAORI}export class ${name} extends Tool {}\n`
    assert.deepEqual(read(text), { sure: [key], loose: [] })
  })
}

void test('one class name twice in a file gives one key each way', () => {
  const twice = `${BAORI}export class Lookup extends Tool {}\nexport class LookUp2 extends Tool {}\n`
  assert.deepEqual(read(twice).sure, ['lookup', 'look-up2'])
  const same = `${BAORI}export class AB extends Tool {}\nexport class Ab extends Tool {}\n`
  assert.deepEqual(read(same), { sure: ['ab'], loose: [] })
  const helpers = 'class AB extends E {}\nclass Ab extends E {}\n'
  assert.deepEqual(read(helpers), { sure: [], loose: ['ab'] })
})

const loose: readonly (readonly [string, string])[] = [
  ['a class not exported', `${BAORI}class Lookup extends Tool {}\n`],
  ['an export list naming another', `${BAORI}class Lookup extends Tool {}\nexport { Other }\n`],
  ['a helper base', 'export class Lookup extends Error {}\n'],
  [
    'a namespace base',
    "import * as lib from '../lib.js'\nexport class Lookup extends lib.Base {}\n",
  ],
  ['a default import member', "import kit from 'kit'\nexport class Lookup extends kit.Base {}\n"],
  ['a mixin', `${BAORI}export class Lookup extends mix(Tool) {}\n`],
  [
    'another name from baori',
    "import { AiStep } from 'baori'\nexport class Lookup extends AiStep {}\n",
  ],
  [
    'another member of baori',
    "import * as b from 'baori'\nexport class Lookup extends b.Base {}\n",
  ],
  ['a bracketed base', `${BAORI}export class Lookup extends (Tool) {}\n`],
  ['a member after the base', `${BAORI}export class Lookup extends Tool.Inner<T>() {}\n`],
  ['a mixin constant', `${BAORI}const Base = mix(Tool)\nexport class Lookup extends Base {}\n`],
  ['a require', "const { Tool } = require('baori')\nexport class Lookup extends Tool {}\n"],
  ['an import equals', "import Tool = require('baori')\nexport class Lookup extends Tool {}\n"],
  [
    'a third party Tool',
    "import { Tool } from '@acme/kit/tools'\nexport class Lookup extends Tool {}\n",
  ],
  [
    'an own lib Tool',
    "import { Tool } from '../../lib/Tool.js'\nexport class Lookup extends Tool {}\n",
  ],
  [
    'an own src index',
    "import { Tool } from '../../src/index.js'\nexport class Lookup extends Tool {}\n",
  ],
  [
    'an own Tool of a namespace',
    "import * as k from '../k.js'\nexport class Lookup extends k.Tool {}\n",
  ],
  ['no import at all', 'export class Lookup extends Tool {}\n'],
  ['a local class named Tool', 'class Tool {}\nexport class Lookup extends Tool {}\n'],
  [
    'a type only import',
    "import type { Tool } from 'baori'\nexport class Lookup extends Tool {}\n",
  ],
  ['a type only name', "import { type Tool } from 'baori'\nexport class Lookup extends Tool {}\n"],
  ['a default named Tool', "import Tool from 'baori'\nexport class Lookup extends Tool {}\n"],
  [
    'the alias not used',
    "import { Tool as T } from 'baori'\nexport class Lookup extends Tool {}\n",
  ],
  [
    'a re-export, no binding',
    "export { Tool } from 'baori'\nexport class Lookup extends Tool {}\n",
  ],
  ['a declared class', `${BAORI}declare class Lookup extends Tool {}\n`],
  ['an exported declared class', `${BAORI}export declare class Lookup extends Tool {}\n`],
  [
    'a class in a factory',
    `${BAORI}export function make() { class Lookup extends Tool {}\n return Lookup }\n`,
  ],
  [
    'a class in a namespace',
    `${BAORI}export namespace N { export class Lookup extends Tool {} }\n`,
  ],
  [
    'an import in a string',
    `const d = "import { Tool as O } from 'baori'"\nexport class Lookup extends O {}\nexport { d }\n`,
  ],
  [
    'an import in a comment',
    `// import { Tool as O } from 'baori'\nexport class Lookup extends O {}\n`,
  ],
  [
    'a from string outside an import',
    `const from = 1\nconst d = { from: 'baori' }\nexport class Lookup extends Tool {}\nexport { d, from }\n`,
  ],
  ['a call after the base generics', `${BAORI}export class Lookup extends Tool<T>() {}\n`],
  ['an escape after the name', `${BAORI}export class Lookup\\u0030 extends Tool {}\n`],
  [
    'generics past the head window',
    `${BAORI}export class Lookup<T extends ${'A|'.repeat(1500)}B> extends Tool {}\n`,
  ],
  [
    'a re-export of its name',
    `${BAORI}class Lookup extends Tool {}\nexport { Lookup } from './other.js'\n`,
  ],
  [
    'a re-export under a new name',
    `${BAORI}class Lookup extends Tool {}\nexport { Lookup as L } from './other.js'\n`,
  ],
  [
    'a re-export with no spaces',
    `${BAORI}class Lookup extends Tool {}\nexport{Lookup}from'./o.js'\n`,
  ],
  ...['opts.export', 'reexport', 'my_export'].map((tail): readonly [string, string] => [
    `a line before that ends in ${tail}`,
    `${BAORI}const k = ${tail}\nclass Lookup extends Tool {}\n`,
  ]),
  ['generics that never close', `${BAORI}export class Lookup<T extends Tool {}\n`],
  ['base generics that never close', `${BAORI}export class Lookup extends Tool<T {}\n`],
]

for (const [what, text] of loose) {
  void test(`loose key only: ${what}`, () => {
    assert.deepEqual(read(text), { sure: [], loose: ['lookup'] })
  })
}

void test('a helper beside a sure tool keeps a loose key of its own', () => {
  const text = `${BAORI}export class Lookup extends Tool {}\nclass NotFound extends Error {}\n`
  assert.deepEqual(read(text), { sure: ['lookup'], loose: ['not-found'] })
})

const none: readonly (readonly [string, string])[] = [
  ['no class', 'export const limits = 1\n'],
  ['an empty file', ''],
  ['a class with no base', 'export class Plain {}\n'],
  ['generics and no base', 'export class Plain<T extends object> {}\n'],
  ['implements and no base', 'export class Plain implements Thing {}\n'],
  ['an abstract class', `${BAORI}export abstract class Base extends Tool {}\n`],
  ['a nameless class with no base', 'export const a = class {}\n'],
  ['an object key', "export const c = { class: 'x', y: {} }\n"],
  ['an object key with a space', "export const c = { class : 'x', y: {} }\n"],
  ['a member', 'export const c = a.class\nconst d = {}\nexport { d }\n'],
  ['a member compared', 'export const c = a.class < 3\n'],
  ['a name ending in class', 'export const c = subclass < 3\n'],
  ['a name starting with class', 'export const classy = 1\n'],
  ['a method named class', 'export const c = { class() { return 1 } }\n'],
  ['class as the last word', 'export const c = { class'],
  ['a nameless class with only implements', 'export const a = class implements Thing {}\n'],
  ['an abstract nameless class', `${BAORI}export default abstract class extends Tool {}\n`],
]

for (const [what, text] of none) {
  void test(`no key: ${what}`, () => {
    assert.deepEqual(read(text), { sure: [], loose: [] })
  })
}

const nameless: readonly (readonly [string, string, readonly string[]])[] = [
  ['a default export', `${BAORI}export default class extends Tool {}\n`, ['look-up']],
  ['generics', `${BAORI}export default class<T> extends Tool<T> {}\n`, ['look-up']],
  [
    'a wrapper call',
    `${BAORI}export const Find = make(class extends Tool {})\n`,
    ['look-up', 'find'],
  ],
  ['a constant', `${BAORI}export const Find = class extends Tool {}\n`, ['look-up', 'find']],
  [
    'the nearest constant',
    `${BAORI}const a = 1\nconst Find = class extends T {}\n`,
    ['look-up', 'find'],
  ],
  ['a constant that has ended', `${BAORI}const a = 1;\nuse(class extends Tool {})\n`, ['look-up']],
  ['no constant', `${BAORI}use(class extends Tool {})\n`, ['look-up']],
  ['two of them', `${BAORI}use(class extends A {})\nuse(class extends B {})\n`, ['look-up']],
  ['an escaped name', `${BAORI}export class \\u004Cook extends Tool {}\n`, ['look-up']],
  ['a misread text', "export default class extends Tool {}\nconst a = 'open\n", ['look-up']],
  [
    'a misread constant',
    "export const Find = class extends Tool {}\nconst a = 'open\n",
    ['look-up', 'find'],
  ],
]

for (const [what, text, keys] of nameless) {
  void test(`a nameless class gives loose keys only: ${what}`, () => {
    assert.deepEqual(read(text, 'LookUp.ts'), { sure: [], loose: keys })
  })
}

void test('a nameless class early in a long file keeps its constant', () => {
  const long = `export const Find = class extends Tool {}\nexport const x = [${'1, '.repeat(1500)}]\n`
  assert.deepEqual(read(long, 'LookUp.ts').loose, ['look-up', 'find'])
})

void test('a misread text keeps the constant over any space', () => {
  const text = "export const   Find = class extends Tool {}\nconst a = 'open\n"
  assert.deepEqual(read(text, 'LookUp.ts').loose, ['look-up', 'find'])
})

void test('a misread nameless class with extends in its generics takes no key from them', () => {
  const text = "export default class extends Mix<T extends A> {}\nconst a = 'open\n"
  assert.deepEqual(read(text, 'LookUp.ts').loose, ['look-up'])
})

void test('a misread text with a word that holds class gives no key', () => {
  assert.deepEqual(read("// classy extends\nconst a = 'open\n").loose, [])
  assert.deepEqual(read("// subclass extends\nconst a = 'open\n").loose, [])
})

void test('a constant far before a nameless class gives no key', () => {
  const far = `const Far = ${'1 + '.repeat(600)}use(class extends Tool {})\n`
  assert.deepEqual(read(far, 'LookUp.ts'), { sure: [], loose: ['look-up'] })
})

void test('a tool file that cannot be read fails loudly, not silently', () => {
  assert.throws(() => readToolFile(join(tmpdir(), 'tool-read-gone', 'Gone.ts')), /ENOENT/)
})

void test('a very large tool file keeps its key', () => {
  const big = 'export interface A {\n  a: string\n}\n'.repeat(30000)
  const spaces = `class${' '.repeat(50000)}Plain {}\n`
  const words = 'class '.repeat(20000)
  const openGenerics = 'class A<'.repeat(50000)
  const text = `${big}${spaces}${BAORI}export class Lookup extends Tool {}\n/* ${words} */\n${openGenerics}`
  assert.deepEqual(read(text).sure, ['lookup'])
})
