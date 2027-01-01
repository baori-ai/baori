// @obligation AC-85 AC-86 AC-87 AC-88 AC-89 AC-90 AC-92 AC-93 AC-94 AC-95 AC-96 AC-97 AC-98 AC-99 AC-110 AC-111 AC-112
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const lambda = (name: string): string => `internal/drivers/aws/lambdart/${name}`
const driver = (name: string): string => `internal/drivers/aws/driver/${name}`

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

void test(
  'AC-86: a stop asked twice raises the flag before the cap, holds every run and ticket, and leaves the console',
  goProof(driver('TestAC86AStopAskedTwiceRaisesTheFlagFirstHoldsEverythingAndLeavesTheConsole')),
)

void test(
  'AC-87: a half that failed is named, and a second press finishes the job without a second stop',
  goProof(
    driver('TestAC87AHalfThatFailedIsNamedAndASecondPressFinishesTheJobOnce'),
    driver('TestAC87AStopWithNeitherHalfIsAnErrorAndTheDriverStandsInForAGuardWithoutTheRight'),
    'internal/egret/location/TestAC87AStopWhoseFlagFailedNamesThatHalfAndTheSameWishAsksAgain',
  ),
)

void test(
  'AC-88: from a cap of 40 with 3 runs the cap reads 34, then 10, and 40 again after release',
  goProof(
    driver('TestAC88TheCapFollowsTheRunningRunsAndComesBackOnRelease'),
    'cmd/guard/TestAC88AWakeUnderAStopLowersTheCapOnceNoRunRuns',
    'cmd/guard/TestAC88ACapAWakeCannotLowerIsLoggedAndTheWakeGoesOn',
  ),
)

void test(
  'AC-89: a person or the console releases a stop, the cap first, and a failed restore leaves it in force',
  goProof(
    driver('TestAC89OnlyAPersonOrTheConsoleReleasesAndTheCapComesBackFirst'),
    driver('TestAC89AReleaseWhoseFlagStaysNamesTheFlagAndAFunctionThatFailsIsAnError'),
    'internal/egret/location/TestAC89EgretsKeyAsksForAReleaseAndIsNotAllowed',
  ),
)

void test(
  "AC-90: the emergency stop keeps the console's lanes, and the two capacity rights are on the own function alone",
  goProof(
    driver('TestScalingWakeSleepAndTheEmergencyStop'),
    driver('TestAC90TheTwoCapacityRightsAreOnTheFunctionsOwnARNAndNowhereElse'),
  ),
)

void test(
  'AC-92: through a flood of refused calls the operator signs in, reads the controls and undoes the stop',
  goProof(lambda('TestAC92TheOperatorSignsInReadsAndUndoesTheStopThroughAFloodOfRefusedCalls')),
)

void test(
  'AC-93: a sleep mode reads back as 0 with 300 seconds or 0.5, and without the right the sleep alone is refused',
  goProof(
    'internal/drivers/aws/rds/TestAC93EachSleepModeReadsBackAsZeroWithThePauseOrHalfAUnit',
    driver('TestAC93WithTheRightMissingSetSleepAloneFailsAndNamesIt'),
    driver('TestAC93TheRightIsOnBaorisOwnClustersAloneAndNoFunctionHoldsIt'),
    'internal/egret/location/TestAC93WithTheRightMissingTheGateRefusesSleepAloneAndNamesTheRight',
  ),
)

void test(
  'AC-94: 20 wakes at once and one 59 seconds later send one statement, each answered within 5 seconds',
  goProof(
    driver('TestAC94TwentyWakesAndOneMoreSendOneStatementAndEachIsAnsweredWithinFiveSeconds'),
    driver('TestAC94AWakeThatFailsAtOnceIsAnErrorAndTheNextOneIsSent'),
    'internal/drivers/aws/waking/TestAC94ALateFailureIsToldToEachAskOfTheMinuteAndSendsNothingMore',
    'internal/drivers/aws/waking/TestAC94TheStatementGoesOnWhenItsCallerHasGoneAndEachDatabaseHasItsOwn',
  ),
)

void test(
  'AC-95: a run that is not finished refuses a removal, and one that is done names every part it keeps, twice the same',
  goProof(
    driver('TestAC95ARunInAnyWaitingOrActiveStateRefusesTheRemovalAndNothingIsDeleted'),
    driver('TestAC95ARemovalTakesTheFunctionSchedulesAndDoorsAndNamesEveryPartItKeeps'),
    'internal/egret/location/TestAC95TheGateRefusesARemovalUnderWaitingRunsWithTheirCountAndAge',
  ),
)

void test(
  'AC-96: Egret removes staging and never production, which a present person removes',
  goProof('internal/egret/location/TestAC96EgretRemovesStagingAndOnlyAPresentPersonProduction'),
)

void test(
  'AC-96: an environment nobody said is a test one counts as production until a present person says so',
  goProof(
    'internal/egret/location/TestAC96AnEnvironmentNobodySaidIsATestOneIsTakenForProduction',
    'internal/egret/location/TestAC96OnlyAPresentPersonSaysAnEnvironmentIsNoLongerProduction',
  ),
)

void test(
  'AC-97: baori deploy --remove on AWS works by the same rules and attaches nothing',
  goProof(
    'cmd/deploy/TestAC97OnAWSARemovalWaitsForRunsTakesBothPartsAndAttachesNothing',
    driver('TestAC97AnEnvironmentIsFoundWithoutAnAttachAndItsConnectorGoesUnasked'),
  ),
)

void test(
  'AC-98: of 0, 13, 14, 30 and 31 days only 14 and 30 are taken, nothing is deleted and no expiry rule is written',
  goProof(
    driver('TestAC98OnlyFourteenToThirtyDaysAreTakenAndNothingIsDeletedNorAnyExpiryRuleWritten'),
    driver('TestAC98EgretNeverShortensAndAGuardThatDoesNotAnswerIsAnError'),
  ),
)

void test(
  'AC-99: Egret never shortens retention, a person does, and the longer days of the signed plan still count',
  goProof(
    'internal/egret/location/TestAC99EgretNeverShortensRetentionAndTheSignedPlanStillCounts',
    'cmd/guard/TestAC99TheGatesDaysAreKeptInTheStoreAndReadByTheDailySweepOnLambda',
  ),
)

void test(
  'AC-110: an end of Egret access that failed half way is finished by the same key, and only then is Egret refused',
  goProof(
    'internal/egret/location/TestAC110AnEndThatFailedHalfWayIsFinishedByTheSameKeyWithNoCallTwice',
  ),
)

void test(
  'AC-111: only a present person gives Egret its access back, and no readable record is no access',
  goProof(
    'internal/egret/location/TestAC111AnEndWaitsForTheOperationsOfEgretThatRun',
    'internal/egret/location/TestAC111OnlyAPresentPersonGivesTheAccessBackAndNoRecordIsNoAccess',
  ),
)

void test(
  'AC-112: each run database is left as a person chose or pausing, and the answer says which',
  goProof(
    'internal/egret/location/TestAC112EachDatabaseIsLeftAsAPersonChoseOrPausingAndTheAnswerSaysWhich',
  ),
)

void test(
  'AC-89: a cap AWS never answered for is never called restored while it may still be low',
  goProof(
    'internal/controls/capacity/TestAC89ACapAWSNeverAnsweredForIsNotCalledRestoredByTheNextUndo',
    'internal/controls/capacity/TestAC89ALoweringAWSNeverAnsweredIsNotCalledLoweredAndIsPutBack',
    'internal/controls/capacity/TestAC89AnUndoCutShortBeforeAWSAnsweredLeavesTheCapNotedAsNotBack',
    'internal/controls/TestAC89AnUndoThatRunsWhileTheCapGoesDownWins',
  ),
)

void test(
  'AC-112: a sleep set after an end stopped half way, or whose answer was lost, is handed back too',
  goProof(
    'internal/egret/location/TestAC112ASleepSetAfterAnEndStoppedHalfWayIsHandedBackToo',
    'internal/egret/location/TestAC112ASettingWhoseAnswerWasLostIsHandedBack',
    'internal/egret/location/TestAC112OnlyKeptRecordsCountAsAttachmentsAndABrokenOneIsAnError',
  ),
)

void test(
  'AC-95: a run that starts during a removal keeps its function, and the same removal finishes later',
  goProof(driver('TestAC95ARunThatStartsDuringARemovalKeepsItsFunction')),
)
