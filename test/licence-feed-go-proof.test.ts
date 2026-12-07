// @obligation AC-43
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const feed = (name: string): string => `internal/egret/licencefeed/${name}`
const egret = (name: string): string => `internal/egret/${name}`

void test(
  'AC-43: a weekly renewal keeps a licence alive through a three week outage',
  goProof(feed('TestAC43AWeeklyRenewalKeepsALicenceAliveThroughAThreeWeekOutage')),
)

void test(
  'AC-43: a licence signed by another key is refused even when Egret relays it',
  goProof(feed('TestAC43ALicenceSignedByAnotherKeyIsRefusedEvenWhenEgretRelaysIt')),
)

void test(
  'AC-43: a reversed closed licence runs again at once',
  goProof(feed('TestAC43AReversedClosedLicenceRunsAgainAtOnce')),
)

void test(
  'AC-43: a bad licence never fails the whole sync',
  goProof(feed('TestAC43ABadLicenceNeverFailsTheWholeSync')),
)

void test(
  'AC-43: a delivered sync hands its licences to the sink once',
  goProof(egret('TestAC43ADeliveredSyncHandsItsLicencesToTheSinkOnce')),
)

void test(
  'AC-43: a licence on a not delivered sync is never taken',
  goProof(egret('TestAC43ALicenceOnANotDeliveredSyncIsNeverTaken')),
)

void test(
  'AC-43: desired and config on the sync reply stay refused',
  goProof(egret('TestAC43DesiredAndConfigOnTheSyncReplyStayRefused')),
)

void test(
  'AC-43: the feed hands the renewer no more licences than the contract carries',
  goProof(feed('TestAC43AFeedHandsTheRenewerNoMoreThanTheContractCarries')),
)

void test(
  'AC-43: a feed with no renewer or no log takes nothing and never panics',
  goProof(feed('TestAC43AFeedWithNoRenewerOrNoLogTakesNothingAndNeverPanics')),
)
