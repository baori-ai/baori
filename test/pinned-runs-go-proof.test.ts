// @obligation AC-100 AC-101 AC-102 AC-103 AC-104 AC-105 AC-106 AC-108 AC-109
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const resume = (name: string): string => `cmd/guard/keyedwire/${name}`
const driver = (name: string): string => `internal/drivers/aws/driver/${name}`
const engine = (name: string): string => `internal/engine/${name}`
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
    'cmd/deploy/TestAC103ADeployOverTheLimitIsRefusedBeforeItPushesOrMakesOrAttachesAnything',
    'internal/egret/engine/TestAC103PushedAsGivesTheDigestAnImageHasInOneRepositoryOnly',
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

void test(
  'AC-105: an answered run goes once to the version it started on, which finishes it, and the live one does nothing',
  goProof(
    resume('TestAC105AnAnsweredRunGoesOnceToTheVersionItStartedOnAndFinishesThere'),
    resume('TestAC105ARunWithNoRecordedVersionGoesOnLive'),
    resume('TestAC105AHandOverWaitsForTheRunAndLeavesOneThatEnded'),
    'cmd/guard/TestAC105AGuardOnLambdaHandsARunOfAnotherVersionToIt',
    resume('TestAC105OneFailedReadOrWriteNeitherLosesARunNorLetsAnotherVersionFinishIt'),
    resume('TestAC105OneFailedReadOrWriteLeavesARunOfItsOwnVersionToTheNextSweep'),
    engine('TestAC105AnAnswerTheRunNeverHeardOfIsWrittenOnceByTheNextSweepAndNotUnderAPause'),
    engine('TestAC105ADeadlineTheRunNeverHeardOfStopsItAtTheNextSweep'),
    engine('TestAC105TheEngineItselfRefusesToDriveARunOfAnotherVersion'),
  ),
)

void test(
  'AC-106: with no version to go on with a run stays parked with its reason, and a stop invokes none',
  goProof(
    resume('TestAC106ARunNoVersionMayGoOnWithStaysParkedAndTheLiveVersionLeavesItAlone'),
    resume('TestAC106AStopInForceInvokesNoVersionAndItsReleaseHandsTheRunOver'),
    resume('TestAC106AHandOverThatFailedIsTriedAgainByTheNextSweep'),
    'internal/store/sqlstore/keeptable/TestAC106APulledReleaseStaysPulledAndItsSecondPullSaysSo',
    driver('TestAC106APullIsMarkedInTheEnvironmentsOwnRunDatabase'),
    gate('TestAC106APullReachesTheGuardOfEachEnvironmentOfItsNameAlone'),
    'internal/egret/road/TestAC106APullIsToldToTheGuardsAndAgainWhenOneCouldNotBeReached',
  ),
)

void test(
  'AC-108: only an image nothing needs is safe to delete, and none once a run names no release or a read failed',
  goProof(
    driver('TestAC108OnlyAnImageNothingNeedsIsSafeAndNoneOnceSomethingIsUnknown'),
    driver('TestAC108AFunctionThatCannotBeReadGivesNoReport'),
    'cmd/deploy/TestAC108TheImageReportNamesWhatNeedsEachImageAndChangesNothing',
  ),
)

void test(
  'AC-109: the image report writes nothing, never reaches the registry and needs no new right',
  goProof(
    driver('TestAC109TheImageReportWritesNothingAndNeverReachesTheRegistry'),
    driver('TestAC5NeededHoldsTheTokenAndPushRightsAndNoDeleteOrLifecycleRight'),
  ),
)
