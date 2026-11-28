import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// @obligation AC-22
void test(
  'SD-07: the Data API retries only unsent or read calls and keeps the cause',
  goProof('internal/store/dataapi/TestAC22RetriesOnlyUnsentOrReadCallsWithCause'),
)
