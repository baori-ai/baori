import type { CatalogCode } from '../../src/index.js'
import { deployPinMismatch } from '../../src/errors/deploy/deploy-errors.js'
import { releaseCiProduction, releaseCiPrompt } from '../../src/release/release-errors.js'
import { serverRefusal, serverRefusalCodes } from '../../src/seams/server-refusals.js'

const raises = (build: () => Error) => async (): Promise<void> => {
  await Promise.resolve()
  throw build()
}

/** The catalog cases of the server refusals, the runtime pin and the CI release (FR-5). */
export const efRefusalCases: readonly (readonly [CatalogCode, string, () => Promise<unknown>])[] = [
  ...serverRefusalCodes.map(
    (code) => [code, `a server refusal ${code}`, raises(() => serverRefusal(code))] as const,
  ),
  ['deploy-pin-mismatch', 'a runtime that is not the pinned one', raises(deployPinMismatch)],
  ['release-ci-production', 'a CI release to production', raises(releaseCiProduction)],
  ['release-ci-prompt', 'a CI release that would ask a question', raises(releaseCiPrompt)],
]
