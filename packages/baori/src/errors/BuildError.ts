import type { CatalogCode } from './codes.js'

/** The one error the compiler raises: a sentence that says the fix, and its catalog code. */
export class BuildError extends Error {
  override readonly name = 'BuildError'
  readonly code: CatalogCode

  constructor(code: CatalogCode, message: string, options?: ErrorOptions) {
    super(message, options)
    this.code = code
  }
}
