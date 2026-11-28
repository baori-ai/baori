/**
 * The rows of the table of proving tests that the pinned deploy change (EF-04), the keyless release change (EF-19) and
 * the Phase I connector and pin change add, as package/TestName, merged into the rows of the same id so the table
 * stays equal to the @obligation tags of the Go tests.
 */
export const deployPinProofs: Record<string, string[]> = {
  'AC-1': ['cmd/deploy/TestAC1EF04AFreshServerGetsThePinnedRuntimeAndTheTrustPolicySetting'],
  'AC-2': ['cmd/deploy/TestAC2EF04TheImagePayloadAndSignatureFlagsAreUnknown'],
  'AC-4': [
    'cmd/deploy/TestAC4EF04ARerunOnlyUpdatesTheRuntimeAndKeepsTheSetting',
    'cmd/deploy/TestAC4EF04TheRealEngineHandsTheTrustPolicySettingToBothContainers',
    'internal/drivers/aws/driver/TestAC4EF04TheFunctionKeepsTheFirstTrustPolicySetting',
    'internal/drivers/server/TestAC4EF04TheTrustPolicySettingIsSetOnceAndReachesTheContainer',
  ],
  'AC-6': [
    'cmd/deploy/TestAC6EF04ARuntimeWhoseDigestDiffersFromThePinIsRefused',
    'cmd/deploy/TestAC6EF04AnAWSBaseImageOtherThanThePinIsRefused',
    'cmd/deploy/TestAC6EF04TheCustomersKeyFlagIsGone',
    'cmd/deploy/TestAC6EF04TheEmbeddedPinIsReadAndNeverFetchedByTag',
    'cmd/deploy/TestAC6EF04TheEmbeddedReleaseKeyIsReadWithNoLocalKeyFile',
  ],
  'AC-10': ['cmd/deploy/TestAC10APayloadWhoseSignatureDoesNotMatchIsAPinMismatch'],
  'AC-16': ['cmd/deploy/TestAC16AShippedBuildIgnoresThePinAndKeyOverrides'],
  'AC-17': [
    'cmd/deploy/TestAC17AnAWSDeployInstallsTheConnectorFromTheSamePin',
    'internal/drivers/aws/driver/TestAC17TheConnectorIsInstalledBesideTheRuntimeAfterTheSameSignatureCheck',
  ],
  'AC-18': [
    'cmd/deploy/TestAC18AFailedAWSConnectorInstallNamesItsStepAndARetry',
    'internal/drivers/aws/driver/TestAC18AFailedConnectorInstallRollsBackAndLeavesTheRuntime',
    'internal/drivers/aws/driver/TestAC18AFirstConnectorInstallThatFailsHasNothingToPutBack',
  ],
  'AC-19': [
    'cmd/deploy/TestAC19ATargetThatCannotRemoveForGoodSaysSoAndChangesNothing',
    'internal/drivers/server/TestAC19ForgetDropsOneEnvironmentKeepsItsDataAndLeavesTheOther',
  ],
  'AC-30': [
    'internal/dsse/keyless/TestEF19AC30InTotoStillVerifiesKeyless',
    'internal/dsse/keyless/TestEF19AC30ReleaseKeylessIdentityIsExact',
    'internal/dsse/keyless/TestEF19AC30ReleaseKeylessRefusesWhatSigstoreRefuses',
    'internal/dsse/keyless/TestEF19AC30ReleasePayloadTypeVerifiesKeyless',
  ],
  'EF-04': [
    'cmd/deploy/TestAC1EF04AFreshServerGetsThePinnedRuntimeAndTheTrustPolicySetting',
    'cmd/deploy/TestAC2EF04TheImagePayloadAndSignatureFlagsAreUnknown',
    'cmd/deploy/TestAC4EF04ARerunOnlyUpdatesTheRuntimeAndKeepsTheSetting',
    'cmd/deploy/TestAC4EF04TheRealEngineHandsTheTrustPolicySettingToBothContainers',
    'cmd/deploy/TestAC6EF04ARuntimeWhoseDigestDiffersFromThePinIsRefused',
    'cmd/deploy/TestAC6EF04AnAWSBaseImageOtherThanThePinIsRefused',
    'cmd/deploy/TestAC6EF04TheCustomersKeyFlagIsGone',
    'cmd/deploy/TestAC6EF04TheEmbeddedPinIsReadAndNeverFetchedByTag',
    'cmd/deploy/TestAC6EF04TheEmbeddedReleaseKeyIsReadWithNoLocalKeyFile',
    'internal/drivers/aws/driver/TestAC4EF04TheFunctionKeepsTheFirstTrustPolicySetting',
    'internal/drivers/server/TestAC4EF04TheTrustPolicySettingIsSetOnceAndReachesTheContainer',
  ],
  'PI-04': ['cmd/deploy/TestAC17AnAWSDeployInstallsTheConnectorFromTheSamePin'],
}
