// @obligation AC-33
// @obligation AC-35
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const location = (name: string): string => `internal/egret/location/${name}`

void test(
  'AC-33: an unsigned body, a bad bundle, a wrong media type and a key outside the policy are refused',
  goProof(location('TestAC33UnsignedOrBadlySignedCallersAreRefused')),
)

void test(
  'AC-33: a caller the environment trust policy does not allow is refused',
  goProof(location('TestAC33ACallerTheEnvironmentTrustPolicyDoesNotAllowIsRefused')),
)

void test(
  'AC-33: a production call without a present person is refused with location-needs-person',
  goProof(location('TestAC33AProductionCallWithoutAPresentPersonIsRefused')),
)

void test(
  'AC-33: another location or environment, an expired request and a replayed request are refused',
  goProof(location('TestAC33OtherPlacesExpiredAndReplayedRequestsAreRefused')),
)

void test(
  'AC-33: a driver failure lets the same request finish the call',
  goProof(location('TestAC33ADriverFailureLetsTheSameRequestFinishTheCall')),
)

void test(
  'AC-33: every allowed call is audited with who, when and which environment',
  goProof(location('TestAC33EveryAllowedCallIsAuditedWithWhoWhenAndWhichEnvironment')),
)

void test(
  'AC-33: the trust policy of each environment decides who may call',
  goProof(location('TestAC33EachEnvironmentTrustPolicyDecidesWhoMayCall')),
)

void test(
  'AC-33: the replay guard keeps its marks on disk until they run out',
  goProof(location('TestAC33TheReplayGuardHoldsMarksUntilTheyRunOut')),
)

void test(
  'AC-33: a released mark frees the request and a bad mark is never a file',
  goProof(location('TestAC33AReleasedMarkFreesTheRequestAndABadMarkIsNeverAFile')),
)

void test(
  'AC-33: a request lives at most five minutes with five seconds of skew',
  goProof(location('TestAC33ARequestLivesAtMostFiveMinutesWithFiveSecondsOfSkew')),
)

void test(
  'AC-33: the gate fails closed without its signers, replay guard or driver',
  goProof(location('TestAC33TheGateFailsClosedWithoutItsParts')),
)

void test(
  'AC-33: a body over the limit is refused before it is read',
  goProof(location('TestAC33ABodyOverTheLimitIsRefusedBeforeItIsRead')),
)

void test(
  'AC-33: an audit log that cannot be written never undoes the call',
  goProof(location('TestAC33AnAuditLogThatCannotBeWrittenNeverUndoesTheCall')),
)

void test(
  'AC-35: the answer names created resources only and passes the contract',
  goProof(location('TestAC35TheAnswerNamesCreatedResourcesOnly')),
)

void test(
  'AC-35: the memory key never reaches an answer, the audit, a log or an error',
  goProof(location('TestAC35TheMemoryKeyNeverReachesAnAnswerTheAuditALogOrAnError')),
)
