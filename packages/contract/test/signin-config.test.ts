import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { fileURLToPath } from 'node:url'

import { checkSignIn } from '../src/index.js'

const here = dirname(fileURLToPath(import.meta.url))
const exampleNamed = (name: string): Record<string, unknown> =>
  JSON.parse(readFileSync(join(here, '..', 'examples', 'signin', name), 'utf8')) as Record<
    string,
    unknown
  >
const example = (): Record<string, unknown> => exampleNamed('signin.json')

void test('AC-21: the example sign-in config passes checkSignIn', () => {
  assert.equal(checkSignIn(example()).ok, true)
})

void test('AC-21: the example issuer kinds oidc and egret each pass checkSignIn, and another kind is refused', () => {
  const egret = exampleNamed('signin-egret.json')
  assert.equal(checkSignIn(egret).ok, true)
  const issuers = egret.issuers as Record<string, Record<string, unknown>>
  assert.equal(issuers.egret?.kind, 'egret')
  assert.equal((example().issuers as Record<string, Record<string, unknown>>).shop?.kind, 'oidc')
  const other = { ...egret, issuers: { egret: { ...issuers.egret, kind: 'saml' } } }
  assert.equal(checkSignIn(other).ok, false)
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
