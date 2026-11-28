// @obligation AC-30
// @obligation LW-10
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

void test(
  'AC-30: a waitFor step parks with no deadline and no sweep ends it (OQ12 keeps waitFor deadlines open)',
  goProof('internal/engine/TestAC30AWaitForStepParksWithNoDeadlineAndNoSweepEndsIt'),
)
