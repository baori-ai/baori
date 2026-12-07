// @obligation AC-61
// @obligation AC-62
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const egret = (name: string): string => `internal/egret/${name}`

void test(
  'AC-61: a stored CI key the policy lists releases to staging only, never production, until removed',
  goProof(egret('gate/TestAC61AStoredCIKeyReleasesToStagingOnlyWhileListed')),
)

void test(
  'AC-61: a desired state signed by a stored CI key reaches staging on the road',
  goProof(egret('road/TestAC61ADesiredStateSignedByAStoredCIKeyReachesStaging')),
)

void test(
  'AC-61: the policy signers accept a stored CI key for staging as the CI kind',
  goProof(egret('policyapi/TestAC61AStoredCIKeySignsADesiredStateForStaging')),
)

void test(
  'AC-61: a stored CI key never signs for production or anything but a desired state',
  goProof(egret('policyapi/TestAC61AStoredCIKeyNeverSignsForProductionOrAnythingElse')),
)

void test(
  'AC-61: removing the CI key from the trust policy revokes it',
  goProof(egret('policyapi/TestAC61RemovingTheCIKeyFromThePolicyRevokesIt')),
)

void test(
  'AC-61: a CI key check that cannot read the policy fails and names no key',
  goProof(egret('policyapi/TestAC61ACIKeyCheckThatCannotReadThePolicyFailsAndNamesNoKey')),
)

void test(
  'AC-61: a CI key signs nothing with no policy, a broken policy or a broken key set',
  goProof(egret('policyapi/TestAC61ACIKeySignsNothingWithNoPolicyABrokenPolicyOrABrokenKeySet')),
)

void test(
  'AC-62: CircleCI and Buildkite tokens with audience sigstore each get a stable id',
  goProof(egret('policy/ciidentity/TestAC62CircleCIAndBuildkiteTokensGetAStableID')),
)

void test(
  'AC-62: an unknown or wildcard issuer, or another audience, is refused',
  goProof(egret('policy/ciidentity/TestAC62AnUnknownOrWildcardIssuerOrAnotherAudienceIsRefused')),
)

void test(
  'AC-62: a policy names a keyless CircleCI or Buildkite issuer exactly',
  goProof(egret('policy/ciidentity/TestAC62APolicyNamesAKeylessCIIssuerExactly')),
)

void test(
  'AC-62: the gate pins CircleCI and Buildkite keyless identities exactly',
  goProof(egret('gate/TestAC62CircleCIAndBuildkiteKeylessIdentitiesArePinnedExactly')),
)

void test(
  'AC-62: a keyless CircleCI release reaches staging under its pin',
  goProof(egret('gate/TestAC62AKeylessCircleCIReleaseReachesStagingUnderItsPin')),
)

void test(
  'AC-62: a keyless CircleCI desired state verifies under its pin on the road',
  goProof(egret('road/TestAC62AKeylessCircleCIDesiredStateVerifiesUnderItsPin')),
)

void test(
  'AC-62: only CircleCI and Buildkite pins let the exact issuer and subject stand in for 1.15 and 1.17',
  goProof(egret('gate/TestAC62OnlyCircleCIAndBuildkitePinsLetTheSubjectStandInForIds')),
)

void test(
  'AC-62: a CircleCI or Buildkite certificate without 1.15 and 1.17 matches its exact issuer and subject',
  goProof(
    'internal/dsse/keyless/TestAC62CircleCIAndBuildkiteCertificatesMatchOnExactIssuerAndSubject',
  ),
)

void test(
  'AC-62: a GitHub certificate without 1.15 and 1.17 stays identity-name-only',
  goProof('internal/dsse/keyless/TestAC62AGitHubCertificateWithoutIdsStaysNameOnly'),
)
