import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const brain = (name: string): string => `internal/brain/${name}`

// @obligation AC-100
void test(
  'AC-100: an intake tick with nothing queued ends without opening the run database',
  goProof(brain('picture/TestAnEmptyTickSkips')),
)

// @obligation AC-101
void test(
  'AC-101: one intake tick files 5,000 happenings in pages of 500 and leaves the rest queued',
  goProof(brain('picture/TestIntakeTakesFiveThousandInPagesOfFiveHundred')),
)

// @obligation AC-102
void test(
  'AC-102: a happening that fails to file is parked with its error and the batch carries on',
  goProof(brain('picture/TestAFailedHappeningIsParkedAndTheBatchCarriesOn')),
)

// @obligation AC-106
void test(
  'AC-106: GET /api/brain/status carries installed, version, health codes and counts only',
  goProof(brain('board/TestStatusCarriesNoBusinessContent')),
)

// @obligation AC-108
void test(
  'AC-108: with the board mounted and the Brain agents loaded, the See board shows what happened and the brief is stored',
  goProof('cmd/guard/phasehwire/TestTheBrainSeesOnceWired'),
)
