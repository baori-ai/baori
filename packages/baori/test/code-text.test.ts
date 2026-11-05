import assert from 'node:assert/strict'
import { test } from 'node:test'

import { BAORI, read } from './__fixtures__/tool-read.js'

const INNER = 'class Old extends Tool {}'

const hidden: readonly (readonly [string, string])[] = [
  ['a line comment', `// ${INNER}\nexport const a = 1\n`],
  ['a block comment', `/** ${INNER} */\nexport const a = 1\n`],
  ['a single quoted string', `export const a = '${INNER}'\n`],
  ['a double quoted string', `export const a = "${INNER}"\n`],
  ['a string with an escaped quote', `export const a = 'it\\'s ${INNER}'\n`],
  ['a template', `export const a = \`${INNER}\`\n`],
  ['a template with an escaped tick', `export const a = \`\\\` ${INNER}\`\n`],
  ['a nested template', `export const g = (c: boolean) => \`\${c ? \`${INNER}\` : ""}\`\n`],
  ['a substitution holding braces', `export const g = \`\${ { a: 1 }.a } ${INNER}\`\n`],
  ['a substitution holding a string', `export const g = \`\${ '}' } ${INNER}\`\n`],
  ['a substitution holding a comment', `export const g = \`\${ /* } */ 1 } ${INNER}\`\n`],
  ['a regular expression', `export const a = /${INNER}/\n`],
  [
    'a regular expression after return',
    `export function f(s: string) { return /"/.test(s) ? "${INNER}" : "" }\n`,
  ],
  [
    'a regular expression after a keyword',
    `export function* f(s: string) { yield /'/.test(s) ? '${INNER}' : '' }\n`,
  ],
  [
    'a regular expression after an arrow',
    `export const f = (s: string) => /'/.test(s) ? '${INNER}' : ''\n`,
  ],
  ['a regular expression after a brace', `if (a) { b() }\n/'/.test(c) ? '${INNER}' : ''\n`],
  ['a slash in a character set', `export const a = /[/]'/.test('${INNER}')\n`],
  ['a closing bracket then a slash', `export const a = /[a]\\/'/.test('${INNER}')\n`],
  ['a division', `export const a = 1 / 2 / 3 + '${INNER}'.length\n`],
  ['a division after a bracket', `export const a = (1) / 2 + x[0] / 3 + '${INNER}'.length\n`],
  [
    'a division after a word ending like a keyword',
    `const areturn = 2\nexport const a = areturn / 2 / 1 + '${INNER}'.length\n`,
  ],
  ['a division across a line', `export const a = b\n  / c / d + '${INNER}'.length\n`],
]

for (const [what, text] of hidden) {
  void test(`no key: ${what}`, () => {
    assert.deepEqual(read(text), { sure: [], loose: [] })
  })
}

const after: readonly (readonly [string, string])[] = [
  [
    'a quote in a regular expression after return',
    'export function f(s: string) { return /"/.test(s) }\n',
  ],
  [
    'a tick in a regular expression after an arrow',
    'export const f = (s: string) => /`/.test(s)\nexport const q = `x`\n',
  ],
  [
    'a comment opener in a character set',
    'export function f(s: string) { return /[/*]/.test(s) }\n',
  ],
  ['an escaped slash', "export const a = /\\/'/\n"],
  ['a line comment with an apostrophe', "// don't\n"],
  ['a block comment with an apostrophe', "/* can't */\n"],
  ['a line comment at the very end', ''],
  [
    'a division by a word ending like a keyword',
    'const areturn = 2\nexport const a = areturn / 2\n',
  ],
  ['a member named like a keyword', 'export const a = b.return / 2\n'],
  ['braces and a quoted tick in a substitution', "export const g = `${ { a: 1 }.a + '`' }`\n"],
]

for (const [what, before] of after) {
  void test(`a class after ${what} is still read as sure`, () => {
    const text = `${before}${BAORI}export class Lookup extends Tool {}\n// end`
    assert.deepEqual(read(text), { sure: ['lookup'], loose: [] })
  })
}

const misread: readonly (readonly [string, string])[] = [
  ['a string open at the line end', "export const a = 'open\n"],
  ['a string open at the file end', 'export class Lookup extends Tool {}\nexport const a = "open'],
  ['a regular expression open at the line end', 'export const a = /open\n'],
  [
    'a regular expression open at the file end',
    'export class Lookup extends Tool {}\nconst a = /open',
  ],
  ['a template open at the file end', 'const a = `open\n'],
  ['a substitution open at the file end', 'const a = `${ open\n'],
  ['a bad token in a substitution', "const a = `${ 'open\n }`\n"],
  ['a quote before a bad token in a substitution', "const a = `it's ${ 'open\n``\n"],
  ['a block comment open at the file end', '/* open\n'],
  ['a misread after a bracket', "if (a) /'/.test(b)\n"],
  [
    'a string open across the class',
    "const a = 'open\nexport class Lookup extends Tool {}\nconst b = '\n",
  ],
  [
    'a regular expression open across the class',
    'const a = /open\nexport class Lookup extends Tool {}\nconst b = /\n',
  ],
]

for (const [what, text] of misread) {
  void test(`a misread text falls to loose keys: ${what}`, () => {
    const tail = text.includes('Lookup') ? '' : 'export class Lookup extends Tool {}\n'
    assert.deepEqual(read(`${BAORI}${text}${tail}`), { sure: [], loose: ['lookup'] })
  })
}

void test('a misread text with the class written twice gives one loose key', () => {
  const text = `${BAORI}export class Lookup extends A {}\nexport class Lookup extends B {}\nconst a = 'open\n`
  assert.deepEqual(read(text), { sure: [], loose: ['lookup'] })
})

void test('a misread text with no class gives no key', () => {
  assert.deepEqual(read("export const b = 1\nconst a = 'open\n"), { sure: [], loose: [] })
})
