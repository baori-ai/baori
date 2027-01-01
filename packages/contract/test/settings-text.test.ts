// What the settings documents read as an address or a secret in a text, and that a long hostile text costs no more
// than a plain one of its length.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { checkConfigVersion } from '../src/settings/documents.js'

const first = JSON.parse(
  readFileSync(
    new URL('../conformance/config-version/pass/first-version.json', import.meta.url),
    'utf8',
  ),
) as object

/** What the text of one value is refused for: an address, a secret or nothing. */
const readAs = (value: string): string => {
  const result = checkConfigVersion({ ...first, values: [{ key: 'none', type: 'route', value }] })
  const codes = result.ok ? [] : result.problems.map(({ code }) => code)
  if (codes.includes('settings-address')) return 'address'
  return codes.includes('settings-secret') ? 'secret' : 'nothing'
}

// Built at run time so no line of this file reads as a real token.
const head = ['ey', 'J'].join('')
const eight = 'x'.repeat(8)

// @obligation AC-6
void test('AC-6: a text with a scheme is an address, wherever its letters stand', () => {
  const table: Record<string, string> = {
    'https://api.example.com': 'address',
    'HTTPS://API': 'address',
    'see ftp://files': 'address',
    'a://': 'address',
    'a1+.-://': 'address',
    '9a9://x': 'address',
    '-+.z://x': 'address',
    'one:// two://': 'address',
    ':// a://': 'address',
    '://': 'nothing',
    '123://x': 'nothing',
    '+.-://x': 'nothing',
    'a ://x': 'nothing',
    'a_1://x': 'nothing',
    'é://x': 'nothing',
    'a:/x': 'nothing',
    'a:x//': 'nothing',
    'role:finance-lead': 'nothing',
    'api.example.com': 'nothing',
  }
  for (const [text, wanted] of Object.entries(table)) assert.equal(readAs(text), wanted, text)
})

// @obligation AC-6
void test('AC-6: a text with the first two parts of a web token is a secret, wherever it starts', () => {
  const table: Record<string, string> = {
    [`${head}${eight}.${eight}.`]: 'secret',
    [`${head}${eight}.${eight}.rest`]: 'secret',
    [`ab-${head}${eight}.${eight}.`]: 'secret',
    [`${head}${head}${eight}.${eight}.`]: 'secret',
    [`${head}${eight}${head}.${eight}.`]: 'secret',
    [`one.${head}${eight}.${eight}.`]: 'secret',
    [`${eight}.${eight}.${head}${eight}.${eight}.`]: 'secret',
    [`${head}_-_-_-_-.${eight}.`]: 'secret',
    [`${head}${eight}.${eight}`]: 'nothing',
    [`${head}${eight.slice(1)}.${eight}.`]: 'nothing',
    [`${head}${eight}.${eight.slice(1)}.`]: 'nothing',
    [`${head}${eight}..${eight}.`]: 'nothing',
    [`${head}${eight} .${eight}.`]: 'nothing',
    [`${head}${eight}.xxxx xxxx.`]: 'nothing',
    [`${head.toLowerCase()}${eight}.${eight}.`]: 'nothing',
    [`${eight}.${eight}.`]: 'nothing',
  }
  for (const [text, wanted] of Object.entries(table)) assert.equal(readAs(text), wanted, text)
})

const LENGTH = 300_000
const took = (text: string): number => {
  const from = performance.now()
  assert.notEqual(readAs(text), 'address')
  return performance.now() - from
}

// @obligation AC-6
void test('AC-6: a long text made to be slow costs no more than a plain one of its length, give or take a wide factor', () => {
  const plain = Math.max(1, took('! '.repeat(LENGTH / 2)))
  for (const part of [
    'a',
    'a-',
    '1',
    'a:',
    'a:/',
    head,
    `${head}-`,
    `${head}.`,
    '+1',
    '+1(',
    '12 ',
  ]) {
    const spent = took(part.repeat(Math.ceil(LENGTH / part.length)))
    assert.ok(spent < plain * 500, `${part}: ${String(spent)} ms, plain ${String(plain)} ms`)
  }
})
