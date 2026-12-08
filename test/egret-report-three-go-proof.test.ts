// @obligation AC-12
// @obligation AC-13
// @obligation AC-14
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const egret = (pkg: string, name: string): string => `internal/egret/${pkg}/${name}`

void test(
  'AC-12: the policy summary reports when the policy expires in UTC',
  goProof(egret('policy', 'TestAC12TheSummaryReportsWhenThePolicyExpires')),
)

void test(
  'AC-13: the newest 32 refused releases are kept newest first',
  goProof(egret('observe', 'TestAC13TheNewestThirtyTwoRefusedReleasesAreKeptNewestFirst')),
)

void test(
  'AC-13: a repeated refusal is one entry and off-shape values are left out',
  goProof(egret('observe', 'TestAC13ARepeatedRefusalIsOneEntryAndShapesOffTheContractAreNotKept')),
)

void test(
  'AC-13: the observer fills refused releases from the list',
  goProof(egret('observe', 'TestAC13TheObserverFillsRefusedReleasesFromTheList')),
)

void test(
  'AC-13: every refusal of a release is recorded with its code',
  goProof(egret('apply', 'TestAC13EveryRefusalOfAReleaseIsRecordedWithItsCode')),
)

void test(
  'AC-14: a joined recorder counts as before and keeps the release',
  goProof(egret('observe', 'TestAC14ARecordingCountsAsRefusalsDoAndKeepsTheRelease')),
)

void test(
  'AC-14: a recorder without releases still counts refusals',
  goProof(egret('apply', 'TestAC14ARecorderWithoutReleasesStillCountsRefusals')),
)
