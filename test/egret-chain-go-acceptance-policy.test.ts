import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// @obligation AC-1
void test(
  'AC-1: a key rewritten in place, one device under two key ids and a test key standing in for the second person are refused in Go',
  goProof(
    'internal/egret/policy/TestC10ChainKit',
    'internal/egret/policy/TestRewritingAnotherPersonsKeyInPlace',
    'internal/egret/policy/TestATestKeyNeverStandsInForTheSecondPerson',
    'internal/egret/policy/TestOneDeviceIsNeverTwoKeys',
    'internal/egret/chain/TestKeySetOfLeavesOutAKeyIDBoundToOtherBytes',
  ),
)

// @obligation AC-3
void test(
  'AC-3: break glass records the hold, the warning and the audit of the new key only after the policy is stored',
  goProof(
    'internal/egret/policy/TestAlarmCarriesTheLastBreakGlass',
    'internal/egret/policyapi/TestBreakGlassOnTheServer',
    'cmd/connector/TestBreakGlassRecordsOnlyWhatItStored',
    'internal/egret/policy/TestTwoWritersNeverForkTheChain',
    'internal/egret/chain/TestLockExcludesAnotherHolder',
  ),
)

// @obligation AC-6
void test(
  "AC-6: removing another person's strict key counts strict presence signers alone, and person ids compare without case",
  goProof(
    'internal/egret/policy/TestATestKeyNeverStandsInForTheSecondPerson',
    'internal/egret/policy/TestPersonIDsCompareWithoutCase',
  ),
)

// @obligation AC-8
void test(
  'AC-8: the first policy is checked against the digest the install command carries',
  goProof('internal/egret/policyapi/TestFirstPolicyDigestFromTheInstallCommand'),
)

// @obligation AC-48
void test(
  'AC-48: the policy route limits uploads per signing key once their signatures verified',
  goProof('internal/egret/policyapi/TestOneSignerIsLimitedWhateverItsAddress'),
)

// @obligation AC-52
void test(
  'AC-52: dates are held to the server clock, a removed key never returns under another id, and writes are atomic',
  goProof(
    'internal/egret/policy/TestDatesAreHeldToTheServerClock',
    'internal/egret/policy/TestARemovedKeyNeverReturnsUnderAnotherID',
    'internal/egret/policy/TestAppendNeedsItsLockFile',
    'internal/egret/chain/TestWriteOnceIsAtomic',
  ),
)

// @obligation AC-36
void test(
  'AC-36: an expired policy holds production with production-policy-expired, and a release keeps its own policy',
  goProof(
    'internal/egret/chain/TestServerCodesEqualTheFrozenList',
    'internal/egret/policy/TestAnExpiredPolicyHoldsProduction',
    'internal/egret/policy/TestAlarmsCarryExpiry',
    'internal/egret/policy/TestAnEarlierPolicyKeepsOnlyWhatIsStillTrusted',
    'internal/egret/policy/TestAReleaseSequenceKeepsItsPolicy',
    'internal/egret/policy/TestPinsFailClosed',
  ),
)
