import { BuildError } from '../../errors/BuildError.js'
import type { CatalogCode } from '../../errors/codes.js'

/** A refusal of the signer package as the CLI's own BuildError, with the same code and sentence. */
export function asBuildError(error: unknown): unknown {
  if (error instanceof Error && error.name === 'SignerRefusal' && 'code' in error)
    return new BuildError(error.code as CatalogCode, error.message, { cause: error })
  return error
}
