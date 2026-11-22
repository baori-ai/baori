import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// @obligation AC-40
void test(
  'AC-40: subject erasure reaches every version 14 table once every part is wired',
  goProof('cmd/guard/phasehwire/TestErasureCoversEveryVersion14Table'),
)

// @obligation AC-29
void test(
  'AC-29: a knowledge set homed on an S3 connection is written by Momo and read back as an approved passage',
  goProof('cmd/guard/phasehwire/TestAConnectionHomeIsWrittenAndReadOnceWired'),
)

// @obligation AC-42
void test(
  'AC-42: the hooks layer hides waiting entries on the run database and Postgres drivers and undo restores both',
  goProof('cmd/guard/phasehwire/TestHooksHoldOnEveryDriverOnceWired'),
)

// @obligation AC-52
void test(
  'AC-52: a knowledge proposal and an agent change proposal are answered in the one inbox, filed and ticketed',
  goProof('cmd/guard/phasehwire/TestTheOneInboxCarriesProposalsOnceWired'),
)

// @obligation AC-75
void test(
  'AC-75: an approved knowledge lesson answer resumes Momo and lessons.apply makes it live as a new version',
  goProof('cmd/guard/phasehwire/TestMomoApplyOnceWired'),
)

// @obligation AC-88
void test(
  'AC-88: a whole Momo week on an injected clock proposes, applies, tickets and keeps the health report',
  goProof('cmd/guard/phasehwire/TestAWholeMomoWeekOnceWired'),
)
