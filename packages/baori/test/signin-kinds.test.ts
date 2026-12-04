import assert from 'node:assert/strict'
import { test } from 'node:test'

import { compileApprovers } from '../src/approvers/compile-approvers.js'
import { env, openConfig } from '../src/connections/env.js'
import { accessOf, groupSettings } from '../src/entries/group.js'
import { compileSignIn, defineSignIn, takeSignIn } from '../src/signin/define-signin.js'

openConfig()

const issuer = {
  issuer: env('SHOP_ISSUER'),
  jwks: env('SHOP_JWKS_URL'),
  audience: env('SHOP_AUDIENCE'),
  kinds: ['user', 'client'] as const,
  entries: ['portal'],
}

void test('AC-19: a group by user or client gives its routes that auth kind, and needs a prefix', () => {
  for (const by of ['user', 'client'] as const) {
    const group = groupSettings({ prefix: 'portal', by })
    const access = accessOf({ group, open: false }, 'The route')
    assert.deepEqual(access.auth, { kind: by })
    assert.throws(() => groupSettings({ by }), /needs a prefix/u)
  }
  assert.throws(() => groupSettings({ by: 'person' }), /user, client or none/u)
})

void test('AC-21: config/signin.ts compiles each issuer by its env keys and the console by name', () => {
  defineSignIn({
    issuers: { shop: issuer },
    console: {
      issuer: 'shop',
      clientId: env('CONSOLE_CLIENT_ID'),
      authorize: env('SHOP_AUTHORIZE_URL'),
      token: env('SHOP_TOKEN_URL'),
      environment: env('CONSOLE_ENVIRONMENT'),
      company: env('CONSOLE_COMPANY'),
    },
  })
  const compiled = takeSignIn('config/signin.ts')
  assert.deepEqual(compiled?.issuers.shop, {
    issuer: 'SHOP_ISSUER',
    jwks: 'SHOP_JWKS_URL',
    audience: 'SHOP_AUDIENCE',
    kinds: ['user', 'client'],
    entries: ['portal'],
  })
  assert.deepEqual(compiled.console, {
    issuer: 'shop',
    clientId: 'CONSOLE_CLIENT_ID',
    authorize: 'SHOP_AUTHORIZE_URL',
    token: 'SHOP_TOKEN_URL',
    environment: 'CONSOLE_ENVIRONMENT',
    company: 'CONSOLE_COMPANY',
  })
  assert.equal(takeSignIn('config/signin.ts'), undefined)
})

void test('AC-20: a sign-in config with a forbidden kind, no issuers or an unlisted console is refused', () => {
  const refused = [
    { issuers: { shop: { ...issuer, kinds: ['hs256'] } } },
    {},
    { issuers: { shop: 'https://x' } },
    { issuers: { shop: issuer }, console: { ...issuer, issuer: 'partner', clientId: env('A') } },
  ]
  for (const declared of refused) {
    assert.throws(() => compileSignIn(declared), /config\/signin\.ts/u)
  }
})

void test('AC-28: an approver maps a subject per issuer, never an email', () => {
  const sources = { connections: { format: 1 as const, connections: {} }, packages: [] }
  const compiled = compileApprovers(
    { sara: { roles: ['support-lead'], users: { shop: '00u1sara', partner: 'p-7' } } },
    sources,
  )
  assert.deepEqual(compiled.people, {
    sara: { roles: ['support-lead'], channels: {}, users: { partner: 'p-7', shop: '00u1sara' } },
  })
  assert.throws(
    () => compileApprovers({ sam: { users: { shop: 'sam@shop.example' } } }, sources),
    /never an email/u,
  )
  assert.deepEqual(compileApprovers({ omar: {} }, sources).people, {
    omar: { roles: [], channels: {} },
  })
})
