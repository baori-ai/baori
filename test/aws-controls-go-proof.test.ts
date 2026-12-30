// @obligation AC-85
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const lambda = (name: string): string => `internal/drivers/aws/lambdart/${name}`

void test(
  'AC-85: the control event works as a direct invoke alone and is plain content at every door, queue and schedule',
  goProof(
    lambda('TestAC85TheControlBytesAtADoorAQueueOrAScheduleChangeNoControl'),
    lambda('TestAC85AsADirectInvokeAControlEventIsDone'),
    lambda('TestAC85AnUnknownControlOrAReleaseNoPersonSignedNeverReachesTheGuard'),
    'internal/controls/command/TestAC85ASecondRaiseRecordsNoSecondStopAndTheRecordNamesWhoAsked',
    'cmd/bootstrap/TestAC85AControlEventRunsTheGuardsOwnCommandOnTheImagesStore',
    'cmd/guard/TestAC85TheGuardsOwnCommandRaisesTheStopOnItsKeptStore',
  ),
)
