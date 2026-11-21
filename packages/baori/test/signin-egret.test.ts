import assert from 'node:assert/strict'
import { test } from 'node:test'

import { env, openConfig } from '../src/connections/env.js'
import { compileSignIn, defineSignIn, takeSignIn } from '../src/signin/define-signin.js'

openConfig()

const egret = {
  issuer: env('EGRET_ISSUER'),
  jwks: env('EGRET_JWKS_URL'),
  kinds: ['user'] as const,
  entries: [],
  kind: 'egret' as const,
}

// @obligation AC-21
void test('AC-21: config/signin.ts names Egret as an issuer kind for the console, scoped by env keys', () => {
  defineSignIn({
    issuers: { egret },
    console: {
      issuer: 'egret',
      clientId: env('EGRET_ENVIRONMENT'),
      authorize: env('EGRET_SIGN_IN_URL'),
      token: env('EGRET_EXCHANGE_URL'),
      environment: env('EGRET_ENVIRONMENT'),
      company: env('EGRET_COMPANY'),
      paneOrigin: env('EGRET_APP_ORIGIN'),
    },
  })
  const compiled = takeSignIn('config/signin.ts')
  assert.ok(compiled)
  assert.deepEqual(compiled.issuers.egret, {
    issuer: 'EGRET_ISSUER',
    jwks: 'EGRET_JWKS_URL',
    kinds: ['user'],
    entries: [],
    kind: 'egret',
  })
  assert.deepEqual(compiled.console, {
    issuer: 'egret',
    clientId: 'EGRET_ENVIRONMENT',
    authorize: 'EGRET_SIGN_IN_URL',
    token: 'EGRET_EXCHANGE_URL',
    environment: 'EGRET_ENVIRONMENT',
    company: 'EGRET_COMPANY',
    paneOrigin: 'EGRET_APP_ORIGIN',
  })
})

// @obligation AC-30
void test('AC-30: an issuer kind outside oidc and egret is refused, and a generic issuer needs no kind', () => {
  assert.throws(
    () => compileSignIn({ issuers: { odd: { ...egret, kind: 'saml' } } }),
    /signin-bad-entry|config\/signin\.ts/u,
  )
  const plain = {
    issuer: egret.issuer,
    jwks: egret.jwks,
    kinds: egret.kinds,
    entries: egret.entries,
  }
  const generic = compileSignIn({ issuers: { shop: plain } })
  assert.equal(JSON.stringify(generic).includes('"kind"'), false)
})
