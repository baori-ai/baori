import assert from 'node:assert/strict'
import { rm } from 'node:fs/promises'
import { test } from 'node:test'

import { signEnvelopeWith, verifyEnvelope } from '@baori/contract/signing'

import { laptopAt, projectIn, releaseType, tempFolder } from './signer-support.ts'

import type * as Signer from '../src/index.ts'

type SignerModule = typeof Signer

// The CLI imports the signer by its package; a stub egret-cli imports it as a second, separate importer. A query
// string gives the second import its own module instance, as a second package would have.
const egretCli = '../src/index.ts?egret-cli'
const viaCli = (): Promise<SignerModule> => import('../src/index.ts')
const viaEgretCli = (): Promise<SignerModule> => import(egretCli)

// @obligation UE-09
// @obligation AC-14
void test('UE-09: the CLI import path and a stub egret-cli importer give the same key, payload and verifying envelope', async () => {
  const home = await tempFolder()
  try {
    const project = await projectIn(home)
    const laptop = laptopAt(home)
    const payload = new TextEncoder().encode('{"release":1}')
    const cli = await (await viaCli()).testKeySigner(project, laptop)
    const egret = await (await viaEgretCli()).testKeySigner(project, laptop)
    assert.equal(cli.keyid, egret.keyid)
    assert.equal(cli.scheme, egret.scheme)
    assert.equal(cli.presence, egret.presence)
    const one = await signEnvelopeWith(releaseType, payload, [cli])
    const two = await signEnvelopeWith(releaseType, payload, [egret])
    assert.equal(one.payload, two.payload)
    assert.equal(one.payloadType, two.payloadType)
    assert.equal(one.signatures[0]?.keyid, two.signatures[0]?.keyid)
    const pem = `-----BEGIN PUBLIC KEY-----\n${cli.publicKey}\n-----END PUBLIC KEY-----\n`
    const keys = [{ keyid: cli.keyid, scheme: cli.scheme, publicKeyPem: pem }]
    for (const envelope of [one, two]) {
      const verified = await verifyEnvelope(JSON.stringify(envelope), {
        payloadType: releaseType,
        keys,
      })
      assert.equal(verified.ok, true)
    }
  } finally {
    await rm(home, { recursive: true, force: true })
  }
})
