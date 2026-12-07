import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// The AWS side of the location gate: each criterion is proved by the Go tests named here, run with fake AWS
// callers on this machine only.
const aws = (name: string): string => `internal/drivers/aws/${name}`

// @obligation AC-30
void test(
  'AC-30: staging and production each get every piece of FR-8',
  goProof(aws('driver/TestAC30StagingAndProductionEachGetEveryPieceOfFR8')),
)

// @obligation AC-30
void test(
  'AC-30: a staging role can never read production',
  goProof(aws('driver/TestAC30AStagingRoleCanNeverReadProduction')),
)

// @obligation AC-30
void test(
  'AC-30: the run database is Aurora 16.3 Serverless v2 with the Data API and a writer',
  goProof(aws('rds/TestAC30TheRunDatabaseIsAurora163ServerlessV2WithTheDataAPIAndAWriter')),
)

// @obligation AC-30
void test(
  'AC-30: an environment gets one queue with one dead-letter queue',
  goProof(aws('sqs/TestAC30AnEnvironmentGetsOneQueueWithOneDeadLetterQueue')),
)

// @obligation AC-30
void test(
  'AC-30: each function reaches its own run database and no other',
  goProof(aws('driver/TestAC30EachFunctionReachesItsOwnRunDatabaseAndNoOther')),
)

// @obligation AC-30
void test(
  'AC-30: the boundary lets an environment role use its queues and run database',
  goProof(aws('driver/TestAC30TheBoundaryLetsAnEnvironmentRoleUseItsQueuesAndRunDatabase')),
)

// @obligation AC-30
void test(
  'AC-30: Reach reads the cluster ARN and the RDS secret ARN and no value',
  goProof(aws('rds/TestAC30ReachReadsTheClusterARNAndTheRDSSecretARNAndNoValue')),
)

// @obligation AC-31
void test(
  'AC-31: the memory key never leaves the gate but into its secret',
  goProof(aws('driver/TestAC31TheMemoryKeyNeverLeavesTheGateButIntoItsSecret')),
)

// @obligation AC-31
void test(
  'AC-31: the memory key is made inside the gate and never given back',
  goProof(aws('secrets/TestAC31TheMemoryKeyIsMadeInsideTheGateAndNeverGivenBack')),
)

// @obligation AC-32
void test(
  'AC-32: the memory key delete is refused while the run database exists',
  goProof(aws('secrets/TestAC32TheMemoryKeyDeleteIsRefusedWhileTheRunDatabaseExists')),
)

// @obligation AC-32
void test(
  'AC-32: an allowed delete keeps a recovery window and never forces',
  goProof(aws('secrets/TestAC32AnAllowedDeleteKeepsARecoveryWindowAndNeverForces')),
)

// @obligation AC-32
void test(
  'AC-32: the driver refuses the memory key delete while the run database exists',
  goProof(aws('driver/TestAC32TheDriverRefusesTheMemoryKeyDeleteWhileTheRunDatabaseExists')),
)

// @obligation AC-34
void test(
  'AC-34: a re-run attach makes nothing twice and keeps the memory key',
  goProof(aws('driver/TestAC34ARerunAttachMakesNothingTwiceAndKeepsTheMemoryKey')),
)

// @obligation AC-34
void test(
  'AC-34: a cluster with the fixed name is found and the missing writer finished',
  goProof(aws('rds/TestAC34AClusterWithTheFixedNameIsFoundAndTheMissingWriterFinished')),
)

// @obligation AC-34
void test(
  'AC-34: a cluster being deleted is refused, not reused',
  goProof(aws('rds/TestAC34AClusterBeingDeletedIsRefusedNotReused')),
)

// @obligation AC-34
void test(
  'AC-34: a queue there with other attributes is brought to these, not made again',
  goProof(aws('sqs/TestAC34AQueueThereWithOtherAttributesIsBroughtToTheseNotMadeAgain')),
)

// @obligation AC-34
void test(
  'AC-34: a re-run never replaces or resends the memory key',
  goProof(aws('secrets/TestAC34ARerunNeverReplacesOrResendsTheMemoryKey')),
)

// @obligation AC-34
void test(
  'AC-34: a re-attach restores a memory key scheduled for deletion',
  goProof(aws('secrets/TestAC34AReattachRestoresAMemoryKeyScheduledForDeletion')),
)

// @obligation AC-34
void test(
  'AC-34: a restore that fails stops the attach',
  goProof(aws('secrets/TestAC34ARestoreThatFailsStopsTheAttach')),
)

// @obligation AC-36
void test(
  'AC-36: a paused run database is retried long enough for a resume after a day',
  goProof(aws('rds/TestAC36APausedRunDatabaseIsRetriedLongEnoughForAResumeAfterADay')),
)

// @obligation AC-37
void test(
  'AC-37: log groups have their retention before the function exists',
  goProof(aws('driver/TestAC37LogGroupsHaveTheirRetentionBeforeTheFunctionExists')),
)

// @obligation AC-37
void test(
  'AC-37: log groups get 7 days in staging and 30 in production before any run',
  goProof(aws('logs/TestAC37LogGroupsGetSevenDaysInStagingAndThirtyInProductionBeforeAnyRun')),
)

// @obligation AC-37
void test(
  'AC-37: a set retention from the allowed list is used and any other is refused',
  goProof(aws('logs/TestAC37ASetRetentionFromTheAllowedListIsUsedAndAnyOtherIsRefused')),
)

// @obligation AC-37
void test(
  'AC-37: a group already there still gets its retention',
  goProof(aws('logs/TestAC37AGroupAlreadyThereStillGetsItsRetention')),
)
