// @obligation AC-74 AC-75 AC-76 AC-77 AC-78 AC-79 AC-80 AC-81 AC-82 AC-83 AC-84
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const gate = (name: string): string => `internal/egret/location/${name}`
const connector = (name: string): string => `cmd/connector/${name}`
const pins = (name: string): string => `cmd/connector/egretpins/${name}`

void test(
  'AC-74: an environment two locations hold takes a stop that names both, and no removal, retention or deploy',
  goProof(gate('TestAC74ASharedEnvironmentTakesAStopAndNoRemovalRetentionOrDeploy')),
)

void test(
  'AC-75: two gate keys overlap, a removed one is trusted no more, and with none Egret may ask nothing',
  goProof(
    gate('TestAC75TwoGateKeysOverlapAndARemovedOneIsTrustedNoMore'),
    gate('TestAC75AGateKeyThePolicyAlsoListsIsTrustedAsNeither'),
  ),
)

void test(
  'AC-76: a gate key used elsewhere, or a third one, stops the start naming the setting',
  goProof(
    connector('TestAC76AGateKeyUsedElsewhereOrAThirdOneStopsTheStart'),
    pins('TestAC76AGateKeyThatIsNoKeyOfItsOwnIsRefusedNamingTheSetting'),
    pins('TestAC76AKeyEgretSignsItsDocumentsWithIsNoGateKeyWhicheverWayItIsPinned'),
  ),
)

void test(
  'AC-77: the gate key opens the operations route and no other signed route',
  goProof(
    connector('TestAC77EgretsGateKeyOpensTheOperationsRouteAndNoOther'),
    connector('TestAC77AGateKeyThePolicyListsAsACIKeyDeploysNothingAndStopsTheNextStart'),
    gate('TestAC77TheGateKeyOpensNoOtherRouteOfTheGate'),
  ),
)

void test(
  'AC-78: each refusal has its own code, reaches no driver and is one audit line',
  goProof(
    gate('TestAC78EachRefusalHasItsOwnCodeAndReachesNoDriver'),
    gate('TestAC78AUsedNonceAndAMissingRoleAreRefusedAfterTheCallerIsProved'),
    'internal/egret/chain/TestAC78TheOperationsRouteEqualsItsOpenAPIRefusals',
  ),
)

void test(
  'AC-79: a request lives 300 seconds and is never from the future',
  goProof(gate('TestAC79ARequestLivesThreeHundredSecondsAndIsNeverFromTheFuture')),
)

void test(
  'AC-80: a retry with the same key gets the kept outcome, also after a restart, and the driver ran once',
  goProof(gate('TestAC80ARetryWithTheSameKeyGetsTheKeptOutcomeAndCallsTheDriverOnce')),
)

void test(
  'AC-81: a failed operation is finished by a freshly signed request and never by the same bytes',
  goProof(gate('TestAC81AFailedOperationIsFinishedByAFreshRequestAndNeverByTheSameBytes')),
)

void test(
  'AC-82: a stop goes before every operation that only waits, so it waits for one at most',
  goProof('internal/egret/location/TestAC82AStopGoesBeforeEveryOperationThatOnlyWaits'),
)

void test(
  'AC-82: a setting signed before the last one is out of date, and a raise never is',
  goProof(
    gate('TestAC82ASettingSignedBeforeTheLastOneIsOldAndARaiseNeverIs'),
    gate('TestAC82AReleaseTheGuardCallsOlderThanItsStopIsOutOfDate'),
    'internal/controls/command/TestAC82AReleaseSignedBeforeTheStopInForceBeganReleasesNothing',
    'internal/drivers/aws/driver/TestAC82AReleaseSignedBeforeAStopOfTheConsoleIsOldAndMovesNothing',
  ),
)

void test(
  'AC-83: with no audit a wake is refused and a stop runs and names the gap, and no driver secret is audited',
  goProof(
    gate('TestAC83WithNoAuditAWakeIsRefusedAndAStopRunsAndNamesTheGap'),
    gate('TestAC83TheAuditSaysWhoAskedWhatAndNeverADriverSecret'),
  ),
)

void test(
  'AC-84: a driver that hangs is given up on after 60 seconds and the lock is free',
  goProof(gate('TestAC84ADriverThatHangsIsGivenUpOnAndTheLockIsFree')),
)
