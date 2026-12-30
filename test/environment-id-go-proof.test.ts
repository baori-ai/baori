import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const everyDriver = [
  'internal/drivers/server/TestServerDriverPassesTheSuite',
  'internal/drivers/aws/driver/TestAwsDriverPassesDrivertest',
  'internal/drivers/azure/TestAC41TheAzureDriverPassesTheSharedSuiteUnchangedOnTheArmFake',
  'internal/drivers/gcp/TestAC47TheGoogleCloudDriverPassesDrivertestOnFakesOfTheDocumentedShapes',
  'internal/drivers/digitalocean/TestDigitalOceanDriverPassesDrivertestOnHttptestFakes',
]
const common = (name: string): string => `internal/drivers/drivercommon/${name}`

void test(
  'AC-42: an environment with no application keeps the id it always had, on every driver',
  goProof(...everyDriver, common('TestTheApplicationJoinsTheDigestAsItsOwnPartAtTheSameLength')),
)

void test(
  'AC-43: two applications with one company and environment name share nothing, on every driver',
  goProof(
    ...everyDriver,
    'internal/drivers/aws/driver/TestAC43TwoApplicationsShareNoRoleQueueStoreOrSecretsPath',
  ),
)

void test(
  'AC-44: an environment of another owner, or of none, is refused before any write, on every driver',
  goProof(
    ...everyDriver,
    common('TestSettleSaysWhoseAnEnvironmentIsBeforeAnyWrite'),
    common('TestTwoOwnersNeverShareATag'),
    'internal/drivers/aws/driver/TestAC44AnOwnerThatCannotBeReadStopsTheAttach',
  ),
)

void test(
  'AC-45: the pinned tables of the driver seam hold what the seam has',
  goProof('internal/drivers/TestDriverMatchesTheB28Table'),
)
