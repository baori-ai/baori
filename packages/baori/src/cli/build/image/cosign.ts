import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { runTool } from './run-tool.js'

/** What to sign: the image digest and the customer's private key. */
interface SignRequest {
  readonly digest: string
  readonly keyPath: string
}

/** What to verify: the image digest, the customer's public key and the signature bundle to check. */
interface VerifyRequest {
  readonly digest: string
  readonly keyPath: string
  readonly signature: string
}

/** How an image is signed. The real one shells cosign; a test gives its own. The result is a bundle. */
export type SignImage = (request: SignRequest) => Promise<string>

/** How a signature bundle is checked. True means it is signed with that key over that digest. */
export type VerifyImage = (request: VerifyRequest) => Promise<boolean>

const passwordless = { COSIGN_PASSWORD: '' }

interface Scratch {
  readonly dir: string
  readonly drop: () => void
}

function scratch(): Scratch {
  const dir = mkdtempSync(join(tmpdir(), 'baori-sign-'))
  return {
    dir,
    drop: () => {
      rmSync(dir, { recursive: true, force: true })
    },
  }
}

/** The real seam: cosign signs the digest as a blob with the private key into a bundle, no registry. */
export const cosignSign: SignImage = async ({ digest, keyPath }) => {
  const { dir, drop } = scratch()
  try {
    const blob = join(dir, 'digest')
    const bundle = join(dir, 'bundle')
    writeFileSync(blob, digest)
    const got = await runTool('cosign', {
      args: ['sign-blob', '--yes', '--key', keyPath, '--bundle', bundle, blob],
      env: passwordless,
    })
    if (got.code !== 0) throw new Error(`cosign sign-blob failed: ${got.stderr.trim()}`)
    return readFileSync(bundle, 'utf8')
  } finally {
    drop()
  }
}

/** The real seam: cosign verifies the signature bundle over the digest with the public key. */
export const cosignVerify: VerifyImage = async ({ digest, keyPath, signature }) => {
  const { dir, drop } = scratch()
  try {
    const blob = join(dir, 'digest')
    const bundle = join(dir, 'bundle')
    writeFileSync(blob, digest)
    writeFileSync(bundle, signature)
    const got = await runTool('cosign', {
      args: ['verify-blob', '--key', keyPath, '--bundle', bundle, blob],
    })
    return got.code === 0
  } finally {
    drop()
  }
}
