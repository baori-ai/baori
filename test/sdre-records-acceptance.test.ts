import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// @obligation AC-4
void test(
  'AC-4: engine Start creates a run with no tenant (D-01M79TFMS7V8VXYM0XF2C45CT0)',
  goProof('internal/engine/TestAC4StartSetsNoTenant'),
)
