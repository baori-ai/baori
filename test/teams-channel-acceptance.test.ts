import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const signing = (name: string): string => `internal/signing/${name}`

void test(
  'FR-53: a Teams token is taken only when signed by an endorsed key for this bot and in time',
  goProof(
    signing('TestAC37ATeamsTokenSignedForThisBotIsTakenWithItsServiceAddress'),
    signing('TestAC37ABadExpiredForeignOrUnendorsedTeamsTokenIsRefused'),
    signing('TestAC37MicrosoftsPublishedKeysAreReadByIDWithTheirEndorsements'),
  ),
)
