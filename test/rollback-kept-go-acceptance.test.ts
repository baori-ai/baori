// Rollback without a rebuild, Go half: a kept release record is untrusted and re-verified before any cloud call, a
// kept image across a non-additive migration is refused, and on AWS the alias is pointed at the kept version.
// @obligation AC-28
// @obligation AC-29
// @obligation AC-30
// @obligation SV-42
// @obligation SV-43
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const kept = 'cmd/deploy/agentimage/'
const aws = 'internal/drivers/aws/driver/'

void test(
  'AC-28: a tampered release record is refused before any cloud change',
  goProof(
    `${kept}TestAC28AVerifiedRecordGivesTheNewestEarlierReleaseAndItsBoundRuntime`,
    `${kept}TestAC28ARecordWithATamperedPartIsRefusedBeforeAnyCloudCall`,
    `${kept}TestAC28ARecordIsRefusedWithoutAReleaseKeyOrACustomerKey`,
    `${kept}TestAC28CheckPinnedVerifiesOneImageAgainstItsBundleBeforeAnyCloudCall`,
  ),
)
void test(
  'AC-29: a kept image whose runtime predates a non-additive migration is refused with a named reason',
  goProof(
    `${kept}TestAC29AKeptImageWhoseRuntimePredatesANonAdditiveMigrationIsRefusedWithANamedReason`,
  ),
)
void test(
  'AC-30: nothing kept is refused naming the recovery and the AWS alias points at the kept version',
  goProof(
    `${kept}TestAC30ARecordNamingNoEarlierReleaseIsRefusedNamingTheRecovery`,
    `${aws}TestAC30RollbackToPointsTheAliasAtTheKeptVersionHoldingTheDigest`,
    `${aws}TestAC30ARerunOfRollbackToChangesNothingTheSecondTime`,
    `${aws}TestAC30RollbackToADigestNoVersionHoldsIsRefusedNamingTheRecovery`,
  ),
)
