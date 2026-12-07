import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const egret = (name: string): string => `internal/egret/${name}`
const apply = (name: string): string => `internal/egret/apply/${name}`
const connector = (name: string): string => `cmd/connector/${name}`

// @obligation AC-70
void test(
  'AC-70: a statement for another server or project is refused statement-audience-mismatch',
  goProof(egret('TestAC70AStatementForAnotherServerOrProjectIsRefused')),
)

// @obligation AC-70
void test(
  'AC-70: an expected audience with no server fails closed',
  goProof(egret('TestAC70AnUnsetExpectedAudienceFailsClosed')),
)

// @obligation AC-70
void test(
  'AC-70: the refusal reaches observed state and a statement for this server applies',
  goProof(apply('TestAC70AStatementForAnotherServerIsRefusedAndShown')),
)

// @obligation AC-70
void test(
  'AC-70: a pipeline with no server in its audience refuses every statement',
  goProof(apply('TestAC70APipelineWithNoAudienceRefusesEveryStatement')),
)

// @obligation AC-70
void test(
  'AC-70: the server is always compared and the project only once a policy names one',
  goProof(egret('TestAC70TheServerIsAlwaysComparedAndTheProjectOnlyOnceAPolicyNamesOne')),
)

// @obligation AC-70
void test(
  'AC-70: with no policy a statement for this server applies and a policy adds the project',
  goProof(apply('TestAC70WithNoPolicyAStatementForThisServerAppliesAndAPolicyAddsTheProject')),
)

// @obligation AC-70
void test(
  'AC-70: the wired connector reads the audience per statement, so a policy arriving later adds the project',
  goProof(
    connector(
      'TestAC70WithNoTrustPolicyAStatementForThisServerAppliesAndAPolicyArrivingLaterAddsTheProject',
    ),
  ),
)

// @obligation AC-70
void test(
  'AC-70: the stand-in addresses its statement to the server the connector checks, by name or enrolled id',
  goProof('cmd/standinegret/TestAC70StandInStatementIsForTheServerTheConnectorChecks'),
)
