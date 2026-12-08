// @obligation AC-63
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { goProof } from './go-proofs/runner.js'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')

// The Go files that used to parse, hold or pass a signing key with a crypto package of their own.
const plumbing = [
  'runtime/cmd/deploy/act.go',
  'runtime/cmd/deploy/rollback.go',
  'runtime/cmd/deploy/targets.go',
  'runtime/cmd/deploy/agentimage/check.go',
  'runtime/cmd/deploy/agentimage/kept.go',
  'runtime/internal/drivers/aws/driver/driver.go',
  'runtime/internal/drivers/azure/driver.go',
  'runtime/internal/drivers/digitalocean/driver.go',
  'runtime/internal/drivers/gcp/driver.go',
  'runtime/internal/drivers/server/driver.go',
  'runtime/internal/drivers/drivertest/signer.go',
]

const banned = [
  'crypto/ecdsa',
  'crypto/ed25519',
  'crypto/rsa',
  'crypto/mldsa',
  'crypto/aes',
  'crypto/cipher',
  'crypto/hmac',
  'crypto/hkdf',
  'crypto/md5',
  'crypto/sha1',
]

void test('AC-63: no key plumbing file imports a banned crypto package', () => {
  for (const file of plumbing) {
    const source = readFileSync(join(root, file), 'utf8')
    for (const name of banned) {
      assert.equal(source.includes(`"${name}"`), false, `${file} imports ${name}`)
    }
  }
})

void test(
  'AC-63: a deploy still checks the signature before it installs, with the key held as a cryptojob key',
  goProof(
    'internal/drivers/gcp/TestAC49ADeployToCloudRunIsByDigestAfterTheSignatureCheckAndPollsTheOperationToTheEnd',
  ),
)
