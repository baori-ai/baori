// @obligation AC-20
// @obligation AC-21
// @obligation AC-22
// @obligation AC-23
// @obligation AC-24
// @obligation AC-25
// @obligation AC-26
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const egret = (name: string): string => `internal/egret/${name}`
const serverid = (name: string): string => `internal/egret/serverid/${name}`
const observe = (name: string): string => `internal/egret/observe/${name}`
const policy = (name: string): string => `internal/egret/policy/${name}`
const policyapi = (name: string): string => `internal/egret/policyapi/${name}`

void test(
  'AC-20: the enrol request carries server_origin and server_name, and with only the origin the name is its host with the port',
  goProof(egret('TestAC20EnrolCarriesTheOriginAndTheNameAndTheNameFallsBackToTheHost')),
)

void test(
  'AC-20: serverid gives BAORI_SERVER_NAME, else the host of the origin with its port, for a trailing slash too',
  goProof(serverid('TestAC20TheNameIsTheSettingElseTheHostWithItsPort')),
)

void test(
  'AC-21: a changed origin or name shows in the next observed state',
  goProof(egret('TestAC21AChangedOriginOrNameShowsOnTheNextSync')),
)

void test(
  'AC-22: a link signed for the reported name passes audience.server and another name is refused view-link-bad',
  goProof(
    serverid('TestAC22ALinkSignedForTheReportedNamePassesTheAudienceCheckAndAnotherNameIsRefused'),
  ),
)

void test(
  'AC-23: the summary reports counts.environments with no limits',
  goProof(policyapi('TestAC23TheSummaryCountsEnvironmentsWhateverTheLimits')),
)

void test(
  'AC-23: no limits shows as no limits block while counts.environments is reported',
  goProof(observe('TestAC23NoLimitsGivesNoLimitsBlockAndTheEnvironmentCountIsStillReported')),
)

void test(
  'AC-24: a road refusal before the runner reaches the next observed state with its code',
  goProof(observe('TestAC24ARoadRefusalBeforeTheRunnerReachesTheNextObservedState')),
)

void test(
  'AC-24: a failed release carries its code in observed state',
  goProof(observe('TestAC24AFailedReleaseCarriesItsCodeInObservedState')),
)

void test(
  'AC-25: the people count is the distinct holders of a strict presence key',
  goProof(policy('TestAC25PeopleAreTheDistinctHoldersOfAStrictPresenceKey')),
)

void test(
  'AC-25: the observed summary counts distinct strict presence key-holders',
  goProof(policyapi('TestAC25TheSummaryCountsDistinctStrictPresenceKeyHolders')),
)

void test(
  'AC-26: no origin enrols without identity and prints how to set it, and a hostile origin is never sent',
  goProof(egret('TestAC26NoOriginEnrolsWithoutIdentityAndPrintsHowToSetIt')),
)

void test(
  'AC-26: a hostile origin is never sent in the enrol request',
  goProof(egret('TestAC26AHostileOriginIsNeverSentInTheEnrolRequest')),
)

void test(
  'AC-23: with limits the limits block and counts.environments agree',
  goProof(observe('TestAC23WithLimitsTheLimitsBlockAndTheEnvironmentCountAgree')),
)

void test(
  'AC-26: a hostile origin gives no identity and the missing sentence says how to set it',
  goProof(serverid('TestAC26AHostileOriginIsNeverGiven')),
)
