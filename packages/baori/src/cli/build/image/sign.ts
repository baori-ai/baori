import { imageUnsigned } from '../../../errors/cli.js'
import type { SignImage, VerifyImage } from './cosign.js'
import type { ImageBuilt } from './docker.js'

/** A signed image: its digest and the signature made over it with the customer's key. */
export interface Signed {
  readonly digest: string
  readonly signature: string
}

/** The public key beside a cosign private key: the .key swapped for .pub, or .pub appended. */
export function publicKeyOf(signKey: string): string {
  return signKey.endsWith('.key') ? `${signKey.slice(0, -4)}.pub` : `${signKey}.pub`
}

/** Signs a built image's digest with the customer's key through the signing seam. */
export async function signBuilt(
  built: ImageBuilt,
  keyPath: string,
  seam: SignImage,
): Promise<Signed> {
  const signature = await seam({ digest: built.digest, keyPath })
  return { digest: built.digest, signature }
}

/** What verifying a built image needs: the image, the key, its signature and the checking seam. */
export interface VerifyBuilt {
  readonly built: ImageBuilt
  readonly keyPath: string
  readonly signature: string
  readonly verify: VerifyImage
}

/**
 * Accepts a built image only when its digest is signed with the customer's key; refuses a wrong key
 * or a tampered image (a digest that no longer matches the signature) with its own sentence.
 */
export async function verifyBuilt(options: VerifyBuilt): Promise<void> {
  const { built, keyPath, signature, verify } = options
  const ok = await verify({ digest: built.digest, keyPath, signature })
  if (!ok) throw imageUnsigned(built.tag)
}
