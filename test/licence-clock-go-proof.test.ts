// @obligation AC-40
// @obligation AC-41
// @obligation AC-42
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const licence = (name: string): string => `internal/learning/licence/${name}`
const control = (name: string): string => `internal/engine/control/${name}`

void test(
  'AC-40: a store agent run is admitted until day 30 and refused at exactly day 30 and one second past',
  goProof(licence('TestAC40AStoreAgentRunIsAdmittedUntilDay30AndNotASecondPast')),
)

void test(
  'AC-40: a closed, badly signed or other agent licence refuses the run',
  goProof(licence('TestAC40AClosedBadlySignedOrOtherAgentsLicenceRefuses')),
)

void test(
  'AC-40: setting the clock back never revives an expired licence',
  goProof(licence('TestAC40SettingTheClockBackNeverRevivesAnExpiredLicence')),
)

void test(
  'AC-40: the licence clock never runs back',
  goProof(licence('TestAC40TheClockNeverRunsBack')),
)

void test(
  'AC-40: a wrong future time read many times moves the kept time a day past the longest licence at most',
  goProof(licence('TestAC40AWrongFutureTimeMovesTheKeptTimeADayPastTheLongestLicenceAtMost')),
)

void test(
  'AC-40: a clock set by a wrong future time comes back once the system time is right with no new licence',
  goProof(
    licence('TestAC40AClockSetByAWrongFutureTimeComesBackOnceTheSystemTimeIsRightWithNoNewLicence'),
  ),
)

void test(
  'AC-40: a clock set back moves on at real speed so an open licence still ends',
  goProof(licence('TestAC40AClockSetBackMovesOnAtRealSpeedSoAnOpenLicenceStillEnds')),
)

void test(
  'AC-40: a vouched issue time ahead of the clock never moves the anchor past it',
  goProof(licence('TestAC40AVouchedIssueTimeAheadOfTheClockNeverMovesTheAnchorPastIt')),
)

void test(
  'AC-40: a newer signed licence brings back a clock set by a wrong future time',
  goProof(licence('TestAC40ANewerSignedLicenceBringsBackAClockSetByAWrongFutureTime')),
)

void test(
  'AC-40: a clock set back is not brought back without a newer signed licence',
  goProof(licence('TestAC40AClockSetBackIsNotBroughtBackWithoutANewerSignedLicence')),
)

void test(
  'AC-40: the run check reads the guard settings and allows dev only',
  goProof(licence('TestAC40RunsFromReadsTheSettingsAndAllowsDevOnly')),
)

void test(
  'AC-40: a renewed licence is taken exactly as signed',
  goProof(licence('TestAC40ARenewedLicenceIsTakenExactlyAsSigned')),
)

void test(
  'AC-40: a licence Egret relays but Eliyce did not sign is refused',
  goProof(licence('TestAC40ALicenceEgretRelaysButEliyceDidNotSignIsRefused')),
)

void test(
  'AC-40: a renewal that cannot run or has nowhere to go is refused',
  goProof(licence('TestAC40ARenewalThatCannotRunOrHasNowhereToGoIsRefused')),
)

void test(
  'AC-41: a running store agent run stops once its licence closes',
  goProof(licence('TestAC41ARunningStoreAgentRunStopsOnceItsLicenceCloses')),
)

void test(
  'AC-41: a closed licence stops and a newer open one runs at once',
  goProof(licence('TestAC41AClosedLicenceStopsAndANewerOpenOneRunsAtOnce')),
)

void test(
  'AC-41: the checkpoint stops a store agent run whose licence closes and it never restarts by itself',
  goProof(control('TestAC41TheCheckpointStopsAStoreAgentRunWhoseLicenceCloses')),
)

void test(
  'AC-41: a control in force is asked before the licence',
  goProof(control('TestAC41AControlInForceIsAskedFirst')),
)

void test(
  'AC-42: a customer own agent never reads a licence',
  goProof(licence('TestAC42ACustomersOwnAgentNeverReadsALicence')),
)

void test(
  'AC-42: a customer own agent is never stopped by a licence',
  goProof(control('TestAC42ACustomersOwnAgentIsNeverStoppedByALicence')),
)
