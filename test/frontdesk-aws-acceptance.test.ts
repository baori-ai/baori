import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const awsDesk = (name: string): string => `internal/drivers/aws/frontdesk/${name}`

// @obligation AC-11
void test(
  'AC-11: an item past its ttl_at that DynamoDB has not swept reads as absent, a put writes and an increment restarts',
  goProof(
    awsDesk('TestAnExpiredRowTheSweepHasNotRemovedReadsAsAbsent'),
    awsDesk('TestTheEmulatorProofsOfTheDeskArePinned'),
  ),
)

// @obligation AC-12
void test(
  'AC-12: a key with an empty tenant is refused before any call on the DynamoDB, in-process and run database desks',
  goProof(
    awsDesk('TestDynamoFrontDeskConformance'),
    'internal/store/frontdesk/TestAC1FrontDeskConformanceOnTheInProcessDesk',
    'internal/store/embedded/TestAC1FrontDeskConformanceOnTheEmbeddedStore',
    'internal/store/conformance/frontdesk/TestAC2ABackendThatKeepsNothingFailsEveryCheck',
    'cmd/guard/storewire/TestTheEnvironmentsTenantIsNeverEmpty',
  ),
)

// @obligation AC-13
void test(
  'AC-13: two tenants writing the same kind and name on the DynamoDB desk each read only their own item',
  goProof(
    awsDesk('TestDynamoFrontDeskConformance'),
    awsDesk('TestTheEmulatorProofsOfTheDeskArePinned'),
  ),
)

// @obligation AC-14
void test(
  'AC-14: a run created without a tenant is kept as default and one with tenant acme as acme, on embedded and Postgres',
  goProof('internal/store/sqlstore/runtenant/TestRunsKeepTheirTenant'),
)

// @obligation AC-15
void test(
  'AC-15: a guard with its tenant set scopes every wake claim, repeat key and status card under it, never empty',
  goProof(
    'cmd/guard/TestTheGuardScopesEveryDeskItemUnderItsTenant',
    'cmd/guard/TestABadTenantStopsTheGuard',
    'cmd/guard/TestTheEmulatorProofOfTheGuardsTenantIsPinned',
    'cmd/guard/storewire/TestARunWithoutATenantIsCreatedUnderTheEnvironmentsTenant',
  ),
)
