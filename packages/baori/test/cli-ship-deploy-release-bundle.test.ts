import assert from 'node:assert/strict'
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkRelease } from '@baori/contract'
import { digestOf, envelopeOfBundle, verifyEnvelope } from '@baori/contract/signing'

import { releaseCommand } from '../src/cli/release/release-command.js'
import { keep } from './cli-support.js'
import { archivePaths, git, testKey } from './release/release-support.js'
import { commandSeams, shopProject, type Scratch } from './release/release-projects.js'

const pem = (der: string): string =>
  `-----BEGIN PUBLIC KEY-----\n${(der.match(/.{1,64}/gu) ?? []).join('\n')}\n-----END PUBLIC KEY-----\n`

const releaseIn = async (scratch: Scratch): Promise<{ folder: string; lines: string[] }> => {
  const io = keep(scratch.root)
  const code = await releaseCommand(
    { target: 'source', sign: 'test', environment: 'staging' },
    io,
    commandSeams(scratch),
  )
  assert.equal(code, 0, io.errors.join('\n'))
  return { folder: join(scratch.root, '.baori/ship/1'), lines: io.lines }
}

const withCaseAndEnv = (scratch: Scratch): void => {
  mkdirSync(join(scratch.root, '.baori/cases'), { recursive: true })
  writeFileSync(join(scratch.root, '.baori/cases/C-01M8A3V1K2J3H4G5F6D7S8A9P0.yaml'), 'case: 1\n')
  writeFileSync(join(scratch.root, '.env.production'), 'SHOP_KEY=fake-key\n')
  git(scratch.root, 'add', '-f', '.env.production')
  git(scratch.root, 'commit', '-q', '-m', 'made-up env, the case left untracked as AC-1806 asks')
}

// @obligation AC-20
void test('AC-20: baori release writes a C8 1.1.0 release, a bundle the signer key verifies, and the source', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    withCaseAndEnv(scratch)
    const { folder, lines } = await releaseIn(scratch)
    assert.ok(
      lines.some((line) => line.includes(folder)),
      lines.join('\n'),
    )
    const payload = readFileSync(join(folder, 'release.json'))
    const release = checkRelease(JSON.parse(payload.toString('utf8')))
    assert.ok(release.ok, JSON.stringify(release))
    assert.equal(release.value.schema_version, '1.1.0')
    assert.equal(release.value.trust_policy, scratch.policy)
    const envelope = envelopeOfBundle(readFileSync(join(folder, 'release.sigstore.json')))
    const key = { keyid: scratch.key.signer.keyid, scheme: scratch.key.signer.scheme }
    const verified = await verifyEnvelope(JSON.stringify(envelope), {
      payloadType: 'application/vnd.baori.release.v1+json',
      keys: [{ ...key, publicKeyPem: pem(scratch.key.publicDer) }],
    })
    assert.ok(verified.ok)
    assert.deepEqual(Buffer.from(verified.bytes), payload)
    const archive = readFileSync(join(folder, 'source.tar.zst'))
    assert.equal(release.value.source_build?.digest, digestOf(archive))
    const paths = archivePaths(archive)
    assert.ok(paths.includes('package-lock.json'))
    assert.ok(!paths.some((path) => path.startsWith('.baori/cases') || path.startsWith('.env')))
  } finally {
    scratch.drop()
  }
})
