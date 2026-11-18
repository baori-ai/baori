import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { fileURLToPath } from 'node:url'

import { checkSignIn } from '../src/index.js'

const here = dirname(fileURLToPath(import.meta.url))
const example = (): Record<string, unknown> =>
  JSON.parse(readFileSync(join(here, '..', 'examples', 'signin', 'signin.json'), 'utf8')) as Record<
    string,
    unknown
  >

void test('AC-21: the example sign-in config passes checkSignIn', () => {
  assert.equal(checkSignIn(example()).ok, true)
})

void test('AC-20: a sign-in config holding a value instead of an env key, or an HS kind, is refused', () => {
  const issuers = example().issuers as Record<string, Record<string, unknown>>
  const valued = {
    ...example(),
    issuers: { shop: { ...issuers.shop, jwks: 'https://keys.example' } },
  }
  const kinds = { ...example(), issuers: { shop: { ...issuers.shop, kinds: ['hs256'] } } }
  assert.equal(checkSignIn(valued).ok, false)
  assert.equal(checkSignIn(kinds).ok, false)
})
