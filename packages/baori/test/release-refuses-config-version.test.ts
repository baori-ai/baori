// @obligation AC-36
import assert from 'node:assert/strict'
import { createPublicKey } from 'node:crypto'
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import {
  digestOf,
  dsseBundleOf,
  refusalOf,
  signEnvelopeWith,
  type PayloadType,
  type PublicKeyRef,
} from '@baori/contract/signing'

import { checkWritten, releaseFiles } from '../src/release/sign.js'
import { contractJson, testKey } from './release/release-support.js'

const configType = 'application/vnd.baori.config-version.v1+json'
const releaseType = 'application/vnd.baori.release.v1+json'
const key = testKey()
const keys: PublicKeyRef[] = [
  {
    keyid: key.signer.keyid,
    scheme: 'ecdsa-p256-sha256',
    publicKeyPem: createPublicKey({
      key: Buffer.from(key.publicDer, 'base64'),
      format: 'der',
      type: 'spki',
    }).export({ type: 'spki', format: 'pem' }),
  },
]

/** A written release folder whose bundle carries the release bytes signed under the given payload type. */
async function writtenUnder(payloadType: PayloadType): Promise<string> {
  const folder = mkdtempSync(join(tmpdir(), 'baori-release-config-'))
  const source = new TextEncoder().encode('a fake source archive')
  const shipped = contractJson('examples/release/ci-other.json') as {
    source_build: { digest: string }
  }
  shipped.source_build.digest = digestOf(source)
  const release = new TextEncoder().encode(JSON.stringify(shipped))
  writeFileSync(join(folder, releaseFiles.source), source)
  const envelope = await signEnvelopeWith(payloadType, release, [key.signer])
  writeFileSync(join(folder, releaseFiles.release), release)
  writeFileSync(join(folder, releaseFiles.bundle), dsseBundleOf(envelope, key.signer.keyid))
  return folder
}

void test('AC-36: the release verifier accepts the same bytes signed under the release payload type', async () => {
  await checkWritten(await writtenUnder(releaseType), { keys })
})

void test('AC-36: the release verifier refuses a config-version envelope with wrong-payload-type', async () => {
  const folder = await writtenUnder(configType)
  const sentence = refusalOf('wrong-payload-type').sentence.replace(/\.$/u, '')
  await assert.rejects(checkWritten(folder, { keys }), (error: unknown) => {
    const refused = error as { code?: string; message: string }
    return refused.code === 'release-check-failed' && refused.message.includes(sentence)
  })
  const bundle = JSON.parse(readFileSync(join(folder, releaseFiles.bundle), 'utf8')) as {
    dsseEnvelope: { payloadType: string }
  }
  assert.equal(bundle.dsseEnvelope.payloadType, configType)
})
