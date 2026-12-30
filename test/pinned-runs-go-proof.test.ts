// @obligation AC-100 AC-101 AC-102 AC-103 AC-104
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const driver = (name: string): string => `internal/drivers/aws/driver/${name}`
const gate = (name: string): string => `internal/egret/location/${name}`

void test(
  'AC-100: the pins count unfinished runs by the release they started on, which no update changes',
  goProof(
    'internal/store/embedded/TestAC1StoreConformanceOnTheEmbeddedStore',
    'internal/store/conformance/TestAC36TheStoreSuiteRunsOnAStoreThatKeepsNothing',
    'cmd/guard/storewire/TestAC100ARunRecordsWhatItStartedOn',
    'cmd/guard/TestAC100GuardPinsPrintsWhatTheRunsOfItsStoreNeed',
    driver('TestAC100TheReleaseIsInTheSettingsOfEachVersionBeforeItIsPublished'),
  ),
)

void test(
  'AC-101: what waiting runs need is read as digests, counts and times and never a run',
  goProof(
    gate('TestAC101ThePinsAnswerHoldsDigestsCountsAndTimesAlone'),
    driver('TestAC101ThePinsComeFromTheEnvironmentsOwnGuardAndHoldNoRun'),
    driver('TestAC101AGuardThatSaysNothingOfItsRunsIsNoAnswerAndNothingLiveIsNoRun'),
  ),
)

void test(
  'AC-102: a rollback goes to the named release and never to one a run pins',
  goProof(driver('TestAC102ARollbackGoesToTheNamedReleaseAndNeverToOneARunPins')),
)

void test(
  'AC-103: a sixth older release with waiting runs needs a signed keep, an eleventh is refused, and rollback and stop pass',
  goProof(
    driver('TestAC103ASixthOlderReleaseNeedsASignedKeepAndAnEleventhIsRefusedEvenSo'),
    driver('TestAC103AKeepOfAReleaseNothingWaitsOnChangesNothing'),
    gate('TestAC103TheGateRefusesADeployOverTheLimitWithItsCountsAndPutsNothingBack'),
    'cmd/deploy/TestAC103ADeployOverTheLimitSaysSoAndNamesTheNextStep',
  ),
)

void test(
  'AC-104: a person cancels the waiting runs of one release, a run with an unknown write is named and stays',
  goProof(
    gate('TestAC104APersonCancelsTheWaitingRunsOfOneReleaseAndAnUnknownWriteStays'),
    'cmd/guard/TestAC104TheGuardsOwnCommandKeepsAReleaseAndSaysSoInItsPins',
    'internal/store/embedded/TestAC1StoreConformanceOnTheEmbeddedStore',
  ),
)
