import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

void test(
  'AC-4: an approval answer from another machine is refused whatever its key, and the same answer from loopback still works',
  goProof('internal/server/TestAC4AnAnswerFromAnotherMachineIsRefusedWhateverItsKey'),
)

void test(
  'TD-01M6JRYSMH: the dev key from another machine is refused on fakes',
  goProof('internal/door/TestTD01M6JRYSMHTheDevKeyFromAnotherMachineIsRefusedOnFakes'),
)
