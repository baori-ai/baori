// @obligation AC-23
// @obligation AC-24
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const assume = (name: string): string => `internal/drivers/aws/assume/${name}`

void test(
  'AC-23: two gate calls send two AssumeRole requests with the external id for 900 seconds',
  goProof(assume('TestAC23TwoGateCallsSendTwoAssumeRoleRequestsWithTheExternalIDFor900Seconds')),
)

void test(
  'AC-23: the STS host is the regional one',
  goProof(assume('TestAC23TheSTSHostIsTheRegionalOne')),
)

void test(
  'AC-23: no credential is cached, logged or returned',
  goProof(assume('TestAC23NoCredentialIsCachedLoggedOrReturned')),
)

void test(
  'AC-24: an STS refusal is a named error and no driver is built',
  goProof(assume('TestAC24AnSTSRefusalIsANamedErrorAndNoDriverIsBuilt')),
)

void test(
  'AC-24: an answer without the credentials is refused',
  goProof(assume('TestAC24AnAnswerWithoutTheCredentialsIsRefused')),
)

void test(
  'AC-24: a missing role or external id is named and asks nothing',
  goProof(assume('TestAC24AMissingRoleOrExternalIDIsNamedAndAsksNothing')),
)
