import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const call = (name: string): string => `internal/drivers/aws/call/${name}`

void test(
  'AC-1: an IAM request to the global host with no endpoint is signed for us-east-1',
  goProof(call('TestAC1AGlobalIAMRequestWithNoSeamIsSignedForUSEast1')),
)

void test(
  'AC-2: a regional lambda request is signed for its own region',
  goProof(call('TestAC2ARegionalLambdaRequestIsSignedForItsOwnRegion')),
)

void test(
  'AC-3: an IAM request through the endpoint seam keeps the client region',
  goProof(call('TestAC3AnIAMRequestThroughTheSeamKeepsTheClientsRegion')),
)

void test(
  'AC-4: a signature mismatch is sent once and names the service and signing region',
  goProof(call('TestAC4ASignatureMismatchIsSentOnceAndNamesTheServiceAndSigningRegion')),
)
