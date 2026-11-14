import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

void test(
  'AC-13: a dropped Stripe create-refund is asked once more with its key and replayed',
  goProof(
    'internal/connector/TestAC13AStripeRefundDroppedAfterItExecutedIsAskedOnceMoreAndReplayed',
    'internal/engine/TestAC13ALiveIdempotentWriteWhoseAnswerDropsIsAskedOnceMoreAndSettlesWithTheReplay',
  ),
)

void test(
  'AC-15: a Slack post-message dropped after send parks as unknown with no retry',
  goProof(
    'internal/connector/TestAC15ASlackPostMessageDroppedAfterSendIsUnknownWithNoRetry',
    'internal/engine/TestAC10AC35ALiveWriteWithNoMechanismThatDropsParksAsUnknownAndIsSentOnce',
  ),
)

void test(
  'AC-44: a Slack answer with ok false ends the step as a stated failure with its reason',
  goProof('internal/connector/TestAC44ASlackAnswerWithOkFalseIsAStatedFailureWithItsReason'),
)
