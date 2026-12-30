import { mkdtempSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import type { CatalogCode } from '../../src/index.js'
import { localPolicy } from '../../src/release/identity.js'
import * as release from '../../src/release/release-errors.js'

const raises = (build: () => Error) => async (): Promise<void> => {
  await Promise.resolve()
  throw build()
}

const reaches = (body: () => unknown) => async (): Promise<void> => {
  await Promise.resolve()
  body()
}

/** The catalog cases of baori release beside the Egret chain codes. */
export const releaseCases: readonly (readonly [CatalogCode, string, () => Promise<unknown>])[] = [
  [
    'release-no-trust-policy',
    'a release with no local trust policy',
    reaches(() => localPolicy(mkdtempSync(join(tmpdir(), 'baori-no-policy-')))),
  ],
  ['release-no-git', 'a release outside git', raises(() => release.releaseNoGit())],
  ['release-no-lockfile', 'a release with no lockfile', raises(() => release.releaseNoLockfile())],
  [
    'release-no-budget',
    'an agent with no run budget',
    raises(() => release.releaseNoBudget('refund')),
  ],
  [
    'release-input-broken',
    'a broken pinned project file',
    raises(() => release.releaseInputBroken('.baori/pinned/project.json', 'it is not JSON')),
  ],
  [
    'release-c8-too-large',
    'a release over 1 MiB',
    raises(() => release.releaseTooLarge(2_000_000)),
  ],
  ['release-sign-failed', 'a signer that fails', raises(() => release.releaseSignFailed('no key'))],
  [
    'release-check-failed',
    'a written release that does not verify',
    raises(() => release.releaseCheckFailed('the signature does not verify')),
  ],
  [
    'release-evals-blocked',
    'an agent under its level',
    raises(() => release.releaseEvalsBlocked(['refund: blocked. It scores 0.5.'])),
  ],
]
