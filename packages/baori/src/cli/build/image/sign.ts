import { imageUnsigned } from '../../../errors/cli.js'
import { payloadOf, signPayload } from '../../ship/simple-signing.js'
import type { SignImage, VerifyImage } from './cosign.js'
import type { ImageBuilt } from './docker.js'

/**
 * A signed image: its digest and repository, the cosign simple-signing payload naming them, the
 * cosign bundle and the base64 signature imagesig checks. baori ship signs the very same payload.
 */
export interface Signed {
  readonly digest: string
  readonly repository: string
  readonly payload: string
  readonly bundle: string
  readonly signature: string
}

/** The repository of an image tag: the tag without its :version, as baori ship names it. */
export function repositoryOf(tag: string): string {
  return tag.replace(/:[^/:]*$/u, '')
}

/** The public key beside a cosign private key: the .key swapped for .pub, or .pub appended. */
export function publicKeyOf(signKey: string): string {
  return signKey.endsWith('.key') ? `${signKey.slice(0, -4)}.pub` : `${signKey}.pub`
}

/**
 * Signs a built image with the customer's key through the signing seam: the cosign simple-signing
 * payload naming its repository and digest, the one format baori ship signs and imagesig checks.
 */
export async function signBuilt(
  built: ImageBuilt,
  keyPath: string,
  seam: SignImage,
): Promise<Signed> {
  const repository = repositoryOf(built.tag)
  const signed = await signPayload(payloadOf(repository, built.digest), keyPath, seam)
  return { digest: built.digest, repository, ...signed }
}

/** What checking a signed image needs: its tag, what signing gave, the public key and the seam. */
export interface VerifySigned {
  readonly tag: string
  readonly signed: Signed
  readonly keyPath: string
  readonly verify: VerifyImage
}

/**
 * Accepts a signed image only when its simple-signing payload names its own digest and its bundle
 * verifies over that payload with the customer's key; anything else is refused in one sentence.
 */
export async function verifySigned(options: VerifySigned): Promise<void> {
  const { tag, signed, keyPath, verify } = options
  const names = signed.payload === payloadOf(signed.repository, signed.digest)
  const ok = names && (await verify({ digest: signed.payload, keyPath, signature: signed.bundle }))
  if (!ok) throw imageUnsigned(tag)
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
