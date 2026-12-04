// @obligation AC-16
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { test } from 'node:test'

import { signConfigVersion, verifyConfigVersion } from '@baori/contract'
import { pae } from '@baori/contract/signing'

import type { Signer } from '../src/types.ts'
import { presenceSigner } from '../src/index.ts'
import {
  fakeHelper,
  fakeKey,
  goodBody,
  helperRan,
  laptopAt,
  projectIn,
  tempFolder,
} from './signer-support.ts'

const configType = 'application/vnd.baori.config-version.v1+json'
const first = JSON.parse(
  await readFile(
    new URL('../../contract/examples/config-version/first-version.json', import.meta.url),
    'utf8',
  ),
) as Record<string, unknown>
const bytesOf = (value: unknown): Uint8Array => new TextEncoder().encode(JSON.stringify(value))
const refusal = /config version that passes its check.*presence helper/u

interface Bench {
  readonly signer: Signer
  readonly helper: string
  readonly keys: { keyid: string; scheme: 'ecdsa-p256-sha256'; publicKeyPem: string }[]
}

async function bench(): Promise<Bench> {
  const base = await tempFolder()
  const key = fakeKey()
  const project = await projectIn(base)
  const helper = await fakeHelper(base, key, goodBody)
  const laptop = laptopAt(base, { BAORI_PRESENCE_HELPER: helper, HOME: base })
  const signer = await presenceSigner(key, { project, laptop, installed: undefined })
  const keys = [
    { keyid: key.keyid, scheme: 'ecdsa-p256-sha256' as const, publicKeyPem: key.publicKeyPem },
  ]
  return { signer, helper, keys }
}

void test('AC-16: the presence signer signs a config version PAE whose document passes its check', async () => {
  const at = await bench()
  const signed = await signConfigVersion(first, [at.signer])
  assert.equal(signed.ok, true)
  const line = JSON.parse(await readFile(`${at.helper}.request`, 'utf8')) as Record<string, unknown>
  assert.equal(line.payload_type, configType)
  const verified = await verifyConfigVersion(signed.envelope, at.keys)
  assert.equal(verified.ok ? verified.value.config_id : verified.code, first.config_id)
})

void test('AC-16: a config version PAE whose document fails its check is refused before the helper runs', async () => {
  const at = await bench()
  const failing = [
    pae(configType, bytesOf({ ...first, sequence: 0 })),
    pae(configType, bytesOf({ ...first, fits: true })),
    pae(configType, new TextEncoder().encode('not json')),
    pae(configType, new Uint8Array([0xff, 0xfe])),
  ]
  for (const bytes of failing) await assert.rejects(at.signer.sign(bytes), refusal)
  assert.equal(await helperRan(at.helper), false)
})

void test('AC-16: a config version PAE whose stated length differs from its payload is refused', async () => {
  const at = await bench()
  const body = JSON.stringify(first)
  const head = `DSSEv1 ${String(configType.length)} ${configType}`
  const odd = [`${head} ${String(body.length + 1)} ${body}`, `${head} ${body}`, head]
  for (const text of odd)
    await assert.rejects(at.signer.sign(new TextEncoder().encode(text)), refusal)
  assert.equal(await helperRan(at.helper), false)
})

void test('AC-16: a payload type Baori does not sign is refused with a sentence that names a config version', async () => {
  const at = await bench()
  await assert.rejects(at.signer.sign(pae('text/plain', bytesOf(first))), (error: unknown) => {
    const sentence = (error as Error).message
    return (
      refusal.test(sentence) &&
      sentence.endsWith('.') &&
      !sentence.includes(String.fromCodePoint(0x2014))
    )
  })
  assert.equal(await helperRan(at.helper), false)
})

void test('AC-16: a release PAE is still signed without a config version check', async () => {
  const at = await bench()
  const sig = await at.signer.sign(pae('application/vnd.baori.release.v1+json', bytesOf(first)))
  assert.equal(sig.length > 0, true)
  assert.equal(await helperRan(at.helper), true)
})
