import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { runTool, type RunTool } from './run-tool.js'

/**
 * What to sign: the blob cosign signs, which is the image's cosign simple-signing payload for
 * baori build and baori ship alike, and the customer's private key.
 */
interface SignRequest {
  readonly digest: string
  readonly keyPath: string
}

/** The form of a signature: the cosign bundle, the one format, or a plain base64 signature made before it. */
export type SignatureForm = 'bundle' | 'base64'

/** What to verify: the signed blob, the customer's public key and the signature to check, a bundle unless named. */
interface VerifyRequest {
  readonly digest: string
  readonly keyPath: string
  readonly signature: string
  readonly form?: SignatureForm
}

/** How an image is signed. The real one shells cosign; a test gives its own. The result is a bundle. */
export type SignImage = (request: SignRequest) => Promise<string>

/**
 * How a signature is checked. True means it is signed with that key over that digest, false that
 * cosign ran and said no; a rejection means cosign could not be run or failed for another reason.
 */
export type VerifyImage = (request: VerifyRequest) => Promise<boolean>

const passwordless = { COSIGN_PASSWORD: '' }

/** Keeps signing offline: no transparency log upload and no signing config fetched from the network. */
const offline = ['--use-signing-config=false', '--tlog-upload=false'] as const

/** A PEM block, so a key body cosign echoes never reaches a log or an error. */
const pemBlock = /-----BEGIN [A-Z ]+-----[\s\S]*?-----END [A-Z ]+-----/gu

/**
 * What cosign said, with the key path and any PEM block taken out, so no key path or key body is
 * logged or thrown.
 */
function redacted(said: string, keyPath: string): string {
  const withoutKeys = said.replace(pemBlock, '[key]')
  return keyPath === '' ? withoutKeys : withoutKeys.split(keyPath).join('[key file]')
}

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

/** Signs through a tool runner. The default runs cosign; a test gives its own runner. */
export function signWith(run: RunTool): SignImage {
  return async ({ digest, keyPath }) => {
    const { dir, drop } = scratch()
    try {
      const blob = join(dir, 'digest')
      const bundle = join(dir, 'bundle')
      writeFileSync(blob, digest)
      const got = await run('cosign', {
        args: ['sign-blob', '--yes', ...offline, '--key', keyPath, '--bundle', bundle, blob],
        env: passwordless,
      })
      if (got.code !== 0) {
        throw new Error(`cosign sign-blob failed: ${redacted(got.stderr.trim(), keyPath)}`)
      }
      return readFileSync(bundle, 'utf8')
    } finally {
      drop()
    }
  }
}

/** Verifies through a tool runner. The default runs cosign; a test gives its own runner. */
export function verifyWith(run: RunTool): VerifyImage {
  return async ({ digest, keyPath, signature, form = 'bundle' }) => {
    const { dir, drop } = scratch()
    try {
      const blob = join(dir, 'digest')
      const file = join(dir, form)
      writeFileSync(blob, digest)
      writeFileSync(file, signature)
      const given = form === 'bundle' ? '--bundle' : '--signature'
      const got = await run('cosign', {
        args: ['verify-blob', '--insecure-ignore-tlog=true', '--key', keyPath, given, file, blob],
      }).catch((error: unknown) => {
        throw new Error(
          `cosign could not be run: ${error instanceof Error ? error.message : String(error)}`,
        )
      })
      if (got.code === 0) return true
      if (refusal.test(got.stderr)) return false
      throw new Error(`cosign verify-blob failed: ${redacted(got.stderr.trim(), keyPath)}`)
    } finally {
      drop()
    }
  }
}

/** What cosign says when it ran and the signature was not made by the key over the blob. */
const refusal =
  /invalid signature|signature.*(?:not|failed).*verif|failed to verify|error verifying|verification failed/iu

/** The real seam: cosign signs the blob with the private key into a bundle, offline, no registry. */
export const cosignSign: SignImage = signWith(runTool)

/** The real seam: cosign verifies the signature bundle over the blob with the public key. */
export const cosignVerify: VerifyImage = verifyWith(runTool)
