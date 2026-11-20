import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { runTool } from './run-tool.js'

/** What to sign: the image digest and the customer's private key. */
export interface SignRequest {
  readonly digest: string
  readonly keyPath: string
}

/** What to verify: the image digest, the customer's public key and the signature to check. */
export interface VerifyRequest {
  readonly digest: string
  readonly keyPath: string
  readonly signature: string
}

/** How an image is signed. The real one shells cosign; a test gives its own. */
export type SignImage = (request: SignRequest) => Promise<string>

/** How a signature is checked. True means it is signed with that key over that digest. */
export type VerifyImage = (request: VerifyRequest) => Promise<boolean>

const passwordless = { COSIGN_PASSWORD: '' }

function scratch(): { dir: string; drop: () => void } {
  const dir = mkdtempSync(join(tmpdir(), 'baori-sign-'))
  return {
    dir,
    drop: () => {
      rmSync(dir, { recursive: true, force: true })
    },
  }
}

/** The real seam: cosign signs the digest as a blob with the private key, no registry needed. */
export const cosignSign: SignImage = async ({ digest, keyPath }) => {
  const { dir, drop } = scratch()
  try {
    const blob = join(dir, 'digest')
    writeFileSync(blob, digest)
    const got = await runTool('cosign', {
      args: ['sign-blob', '--yes', '--key', keyPath, blob],
      env: passwordless,
    })
    if (got.code !== 0) throw new Error(`cosign sign-blob failed: ${got.stderr.trim()}`)
    return got.stdout.trim()
  } finally {
    drop()
  }
}

/** The real seam: cosign verifies the signature over the digest with the public key. */
export const cosignVerify: VerifyImage = async ({ digest, keyPath, signature }) => {
  const { dir, drop } = scratch()
  try {
    const blob = join(dir, 'digest')
    const sig = join(dir, 'signature')
    writeFileSync(blob, digest)
    writeFileSync(sig, signature)
    const got = await runTool('cosign', {
      args: ['verify-blob', '--key', keyPath, '--signature', sig, blob],
    })
    return got.code === 0
  } finally {
    drop()
  }
}
