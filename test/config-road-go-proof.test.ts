// @obligation AC-10 AC-11 AC-12 AC-13 AC-14 AC-15 AC-16 AC-17 AC-18 AC-19
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const road = (name: string): string => `internal/egret/road/${name}`
const settings = (name: string): string => `internal/egret/settings/${name}`

void test(
  'AC-10: a sequence at or below the last applied is refused stale and environments count apart',
  goProof(road('TestAC10AStaleSequenceIsRefusedAndEnvironmentsCountApart')),
)

void test(
  'AC-10: the chain calls a sequence at or below the applied one stale',
  goProof(settings('TestAC10ASequenceAtOrBelowTheAppliedIsStale')),
)

void test(
  'AC-10: applied versions survive a restart per agent and environment',
  goProof(settings('TestAC10AppliedVersionsSurviveARestartPerAgentAndEnvironment')),
)

void test(
  'AC-11: a resend, also two at once, answers already-applied and applies once',
  goProof(road('TestAC11AResendAnswersAlreadyAppliedAndAppliesOnce')),
)

void test(
  'AC-11: the applied version sent again is already applied',
  goProof(settings('TestAC11TheAppliedVersionAgainIsAlreadyApplied')),
)

void test(
  'AC-11: one lock per agent and environment',
  goProof(settings('TestAC11OneLockPerAgentAndEnvironment')),
)

void test(
  "AC-12: a widening needs the owner's strict presence key, never a token or document claim",
  goProof(road('TestAC12AWideningNeedsTheOwnersStrictPresenceKey')),
)

void test(
  'AC-13: an applied version reaches new runs through the overlay',
  goProof(road('TestAC13AnAppliedVersionReachesNewRunsThroughTheOverlay')),
)

void test(
  'AC-13: new runs take the new version, a running run keeps its own, never a mix',
  goProof(settings('TestAC13NewRunsTakeTheNewVersionAndARunningRunKeepsItsOwn')),
)

void test(
  'AC-14: a well-signed version with a person or a secret is refused config-invalid',
  goProof(road('TestAC14AWellSignedVersionWithAPersonOrSecretIsRefused')),
)

void test(
  'AC-14: checkConfigVersion in Go refuses people, secrets and computed fields',
  goProof(settings('TestAC14CheckConfigVersionRefusesPeopleSecretsAndComputedFields')),
)

void test(
  'AC-15: the Go settings table equals code-settings.json',
  goProof(settings('TestAC15GoSettingsTableEqualsCodeSettingsJSON')),
)

void test('AC-15: nine settings are waiting', goProof(settings('TestAC15NineSettingsAreWaiting')))

void test(
  'AC-15: Go classify agrees with every settings-classify pair',
  goProof(settings('TestAC15GoClassifyAgreesWithEveryConformancePair')),
)

void test(
  'AC-15: Go fit agrees with every settings-fit pair',
  goProof(settings('TestAC15GoFitAgreesWithEveryConformancePair')),
)

void test(
  'AC-15: fitOf refuses the nine waiting settings',
  goProof(settings('TestAC15FitOfRefusesTheNineWaitingSettings')),
)

void test(
  'AC-15: CodeSettingsOf reads the release fixture',
  goProof(settings('TestAC15CodeSettingsOfReadsTheReleaseFixture')),
)

void test(
  'AC-16: a rollback is a new version, classified and fit-checked',
  goProof(road('TestAC16ARollbackIsANewVersionClassifiedAndFitted')),
)

void test(
  "AC-17: a setting left out reads as the code's starting value on new runs",
  goProof(settings('TestAC17ASettingLeftOutReadsAsTheCodeStartingValue')),
)

void test(
  'AC-17: a left-out setting is classed against its starting value',
  goProof(settings('TestAC17ALeftOutSettingIsClassedAgainstItsStartingValue')),
)

void test(
  'AC-18: an approver role swap is unknown and needs the owner',
  goProof(settings('TestAC18AnApproverRoleSwapIsUnknownAndNeedsTheOwner')),
)

void test(
  'AC-19: a broken chain is refused and a skip naming the head applies',
  goProof(road('TestAC19ABrokenChainIsRefusedAndASkipNamingTheHeadApplies')),
)

void test(
  'AC-19: every config road refusal reaches observed state with its code',
  goProof(road('TestAC19EveryConfigRefusalReachesObservedState')),
)

void test(
  'AC-19: a store that cannot be written applies nothing',
  goProof(road('TestAC19AStoreThatCannotBeWrittenAppliesNothing')),
)

void test(
  'AC-19: the previous digest must name the applied version',
  goProof(settings('TestAC19ThePreviousDigestMustNameTheAppliedVersion')),
)
