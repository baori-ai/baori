import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// @obligation AC-36
void test(
  'AC-36: the release gate refuses production under an expired policy and admits an earlier policy only for the release sequence pinned to it',
  goProof(
    'internal/egret/gate/TestExpiredPolicyRefusesProductionOnly',
    'internal/egret/gate/TestPinsFailClosed',
    'internal/egret/policy/TestObservedSaysThePolicyExpired',
    'internal/egret/TestTrustPolicyAlarmsInObservedState',
  ),
)

// @obligation AC-30
void test(
  'AC-30: a release naming an earlier policy verifies only for its pinned sequence and only under what the current policy still trusts',
  goProof(
    'internal/egret/gate/TestEarlierPolicyStillSignsItsReleases',
    'internal/egret/gate/TestOlderPolicyCannotRestoreTrust',
  ),
)

// @obligation AC-6
void test(
  'AC-6: the release gate compares person ids without case in the co-signature and the two-person rule',
  goProof(
    'internal/egret/gate/TestCoSignerPersonComparesWithoutCase',
    'internal/egret/gate/TestTwoPersonComparesPersonsWithoutCase',
  ),
)

// @obligation AC-3
void test(
  'AC-3: observed state carries the last break glass as times, a digest and a count',
  goProof(
    'internal/egret/policy/TestObservedCarriesTheLastBreakGlass',
    'internal/egret/TestTrustPolicyAlarmsInObservedState',
  ),
)

// @obligation AC-19
void test(
  'AC-19: the gate ledger tells retention the release each environment runs and the release an approval is pending on',
  goProof(
    'internal/egret/gate/TestServingReleaseIsKept',
    'internal/egret/gate/TestPendingApprovalIsKept',
  ),
)

// @obligation AC-18
void test(
  'AC-18: the wired source route takes a test key on an environment the policy marks test',
  goProof('cmd/connector/TestWiredSourceRouteKnowsItsEnvironment'),
)

// @obligation AC-48
void test(
  'AC-48: the wired public server carries the largest bundle and the upload limiter counts an IPv6 caller by its block',
  goProof(
    'cmd/connector/TestWiredPublicServerTakesTheLargestBundle',
    'internal/egret/chain/TestIPv6CallersCountByTheirBlock',
  ),
)

// @obligation AC-49
void test(
  'AC-49: the public server cuts off slow callers',
  goProof('cmd/connector/TestPublicServerCutsOffSlowCallers'),
)
