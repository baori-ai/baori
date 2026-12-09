// @obligation AC-38
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const egret = (name: string): string => `internal/egret/${name}`

void test(
  'AC-38: the asks sample round-trips with its field names',
  goProof(egret('TestAC38TheAsksSampleRoundTripsWithItsFieldNames')),
)

void test(
  'AC-38: the audit reply sample reads and writes back',
  goProof(egret('TestAC38TheAuditReplySampleReadsAndWritesBack')),
)

void test(
  'AC-38: an approval naming a person is refused',
  goProof(egret('TestAC38AnApprovalNamingAPersonIsRefused')),
)

void test(
  'AC-38: lists past their max are refused',
  goProof(egret('TestAC38ListsPastTheirMaxAreRefused')),
)

void test(
  'AC-38: ask blocks out of shape are refused',
  goProof(egret('TestAC38AskBlocksOutOfShapeAreRefused')),
)

void test('AC-38: no asks leave the fields out', goProof(egret('TestAC38NoAsksLeaveTheFieldsOut')))

void test(
  'AC-38: an audit batch is bounded like licences',
  goProof(egret('TestAC38AnAuditBatchIsBoundedLikeLicences')),
)

void test(
  'AC-38: nil observer listers add nothing',
  goProof(egret('TestAC38NilObserverListersAddNothing')),
)

void test(
  'AC-38: the location deploy route answers the location-upload refusals',
  goProof(egret('TestAC38TheLocationDeployRouteAnswersTheDesiredCodes')),
)

void test(
  'AC-38: the Go check and the schema agree',
  goProof(egret('TestAC38TheGoCheckAndTheSchemaAgree')),
)

void test(
  'AC-38: the audit batch sample fills the Go types',
  goProof(egret('TestAC38TheAuditBatchSampleFillsTheGoTypes')),
)

void test(
  'AC-38: each asks block checks its own shape in package asks',
  goProof(
    'internal/egret/asks/TestAC38EachAsksBlockChecksItsOwnShape',
    'internal/egret/asks/TestAC38AnApprovalOrConfirmationOffItsShapeIsRefused',
  ),
)
