import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const lambdart = (name: string): string => `internal/drivers/aws/lambdart/${name}`

void test(
  'AC-1: a function address request reaches the guard with its key and without its signing or hop headers',
  goProof(
    lambdart(
      'TestAC1AFunctionAddressRequestReachesTheGuardWithItsKeyAndWithoutSigningOrHopHeaders',
    ),
  ),
)

void test(
  'AC-2: the answer streams as the prelude, the separator and each piece as it arrives',
  goProof(lambdart('TestAC2TheAnswerStreamsAsThePreludeTheSeparatorAndEachPieceAsItArrives')),
)

void test(
  "AC-3: the guard's status, content type and cookies travel in the prelude",
  goProof(lambdart('TestAC3TheGuardStatusContentTypeAndCookiesTravelInThePrelude')),
)

void test(
  'AC-4: a failure mid-stream ends with fixed trailers and no secret',
  goProof(lambdart('TestAC4AFailureMidStreamEndsWithFixedTrailersAndNoSecret')),
)

void test(
  'AC-5: a clean end carries no trailers and the loop asks for the next invocation',
  goProof(lambdart('TestAC5ACleanEndCarriesNoTrailersAndTheLoopAsksForTheNextInvocation')),
)

void test(
  'AC-6: only the warm-up ping gets the fixed answer, buffered, and it never reaches the guard',
  goProof(lambdart('TestAC6OnlyTheWarmUpPingGetsTheFixedAnswerBufferedAndItNeverReachesTheGuard')),
)

void test(
  'AC-7: an unreachable guard is reported as an invocation error with no stream',
  goProof(lambdart('TestAC7AnUnreachableGuardIsReportedAsAnInvocationErrorWithNoStream')),
)

void test(
  'AC-8: the stream ends before the deadline with the time limit trailers',
  goProof(lambdart('TestAC8TheStreamEndsBeforeTheDeadlineWithTheTimeLimitTrailers')),
)

void test(
  'AC-9: a loopback call a proxy marked is not local',
  goProof('internal/server/TestAC9ALoopbackCallAProxyMarkedIsNotLocal'),
)

void test(
  'AC-9: each proxied caller has its own ticket bucket and the header from afar is ignored',
  goProof(
    'internal/server/TestAC9EachProxiedCallerHasItsOwnTicketBucketAndTheHeaderFromAfarIsIgnored',
  ),
)

void test(
  'AC-10: every deploy leaves the live alias its streaming address signed with IAM and opens it to nobody else',
  goProof(
    'internal/drivers/aws/driver/TestAC10EveryDeployLeavesTheLiveAliasItsStreamingAddressSignedWithIAMAndOpensItToNobodyElse',
  ),
)

void test(
  'AC-10: a function address set wrong is set back to IAM and streaming',
  goProof('internal/drivers/aws/lambda/TestAC10AFunctionAddressSetWrongIsSetBackToIAMAndStreaming'),
)

void test(
  'AC-11: the rights list holds the right to set a function address back',
  goProof('internal/drivers/aws/driver/TestAC1NeededHoldsEveryRightTheDriverCallsAndNoOther'),
)

void test(
  'AC-12: the server mode logs both up and lives as long as the guard',
  goProof('cmd/bootstrap/TestAC12TheServerModeLogsBothUpAndLivesAsLongAsTheGuard'),
)

const sandbox = (name: string): string =>
  readFileSync(new URL(`../runtime/internal/drivers/aws/sandbox/${name}`, import.meta.url), 'utf8')

void test('AC-13: the streaming ceiling test builds under awssandbox alone and logs how the stream ended', () => {
  const streaming = sandbox('streaming_test.go')
  assert.equal(streaming.split('\n')[0], '//go:build awssandbox')
  assert.match(streaming, /func TestSandboxStreamingCeiling\(/)
  for (const logged of [
    'A8 answer',
    'A8 piece of',
    'A8 the stream ended after',
    'terminal event arrived',
  ])
    assert.ok(streaming.includes(logged), `the test logs "${logged}"`)
  assert.doesNotMatch(sandbox('open_test.go'), /TestSandboxStreamingCeiling/)
})
