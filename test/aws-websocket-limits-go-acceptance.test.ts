import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const client = (name: string): string => `internal/stream/wsclient/${name}`
const probes = (name: string): string => `internal/drivers/aws/sandbox/${name}`

void test(
  'AC-1: every frame size arrives masked and whole over plain and secure connections',
  goProof(client('TestEveryFrameSizeArrivesMaskedAndWholeOverPlainAndSecureConnections')),
)

void test('AC-1: a ping is answered with a pong', goProof(client('TestAPingIsAnsweredWithAPong')))

void test(
  'AC-1: a server ping is answered with a pong',
  goProof(client('TestAServerPingIsAnsweredWithAPongBeforeTheNextFrameIsRead')),
)

void test(
  'AC-2: an upgrade answered with another status fails the dial',
  goProof(client('TestAnUpgradeAnsweredWithAnotherStatusFailsTheDial')),
)

void test('AC-2: a wrong accept fails the dial', goProof(client('TestAWrongAcceptFailsTheDial')))

void test(
  'AC-3: a close frame is read as an error carrying its code',
  goProof(client('TestACloseFrameIsReadAsAnErrorCarryingItsCode')),
)

void test(
  'AC-4: an idle connection is timed to the server close',
  goProof(probes('TestAnIdleConnectionIsTimedToTheServersClose')),
)

void test(
  'AC-4: an idle connection the server keeps is reported open at the ceiling',
  goProof(probes('TestAnIdleConnectionTheServerKeepsIsReportedOpenAtTheCeiling')),
)

void test(
  'AC-5: the keepalive holds a connection past the idle limit to its maximum age',
  goProof(probes('TestTheKeepaliveHoldsAConnectionPastTheIdleLimitToItsMaximumAge')),
)

void test(
  'AC-6: the largest frame is found to within the step',
  goProof(probes('TestTheLargestFrameIsFoundToWithinTheStep')),
)

void test(
  'AC-8: the A4 sandbox test builds under the sandbox tag alone and not from the open file',
  goProof(probes('TestTheA4SandboxTestBuildsUnderTheSandboxTagAloneAndNotFromTheOpenFile')),
)
