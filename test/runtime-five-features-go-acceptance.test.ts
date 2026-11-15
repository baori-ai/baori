import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const guard = (name: string): string => `cmd/guard/${name}`
const fence = (name: string): string => `internal/connections/${name}`
const compatible = (name: string): string => `internal/models/compatible/${name}`
const chat = (name: string): string => `internal/models/chat/${name}`

void test(
  'AC-1: chat, a stream, a tool call and an embedding cross the Transport fence to a Mistral-shaped fixture',
  goProof(
    guard('TestAC1ChatStreamToolCallAndEmbeddingCrossTheTransportFence'),
    compatible('TestAC1AForcedToolCallSpeaksTheMistralDialectAtTheBaseAddress'),
  ),
)

void test(
  'AC-2: a base address outside the connection hosts is refused before any request leaves',
  goProof(guard('TestAC2ABaseAddressOutsideTheConnectionsHostsIsRefusedAtStart')),
)

void test(
  'AC-3: another port, a redirect off the connection and plain http to a private address are refused',
  goProof(
    guard('TestAC3ARedirectAwayFromTheDeclaredHostIsRefusedBeforeItLeaves'),
    fence('TestAC3ARedirectOffTheDeclaredHostIsRefused'),
    fence('TestAC8APrivateServerIsReachedOnlyAtItsExactHostAndPortOverHTTPS'),
  ),
)

void test(
  'AC-4: Mistral tool_choice, id length and 422 are handled; 429 and 5xx retried, other 4xx final',
  goProof(
    chat('TestAC4TheZeroDialectSendsOpenAIKeysAndTheMistralDialectItsOwn'),
    compatible('TestAC4MistralAnswersAreClassifiedRetryableOrFinal'),
    compatible('TestAC4ALengthCutAndALongToolCallIDAreHandled'),
  ),
)

void test(
  'AC-5: a key reflected in an error body, a 401 or a transport error never reaches a sentence',
  goProof(
    guard('TestAC5AKeyReflectedInA401NeverReachesTheSentence'),
    compatible('TestAC5AReflectedKeyNeverReachesTheSentence'),
  ),
)

void test(
  'AC-8: a private model server only at its exact host and port over https, never this machine',
  goProof(
    fence('TestAC8APrivateServerIsReachedOnlyAtItsExactHostAndPortOverHTTPS'),
    fence('TestAC21ASameMachineServerIsReachedOnlyWhenItsConnectionAllowsIt'),
    compatible('TestAC8TheBaseAddressMustBeHTTPSOffThisMachineWithNoUser'),
    guard('TestAC29ALocalConnectionOffThisMachineOrWithNoURLStopsTheGuard'),
  ),
)

void test(
  'AC-9: a stream asks for usage, and an answer without usage is recorded as an estimate',
  goProof(
    compatible('TestAC9AStreamAsksForUsageAndReadsTheMistralUsageFrame'),
    compatible('TestAC9AStreamWithoutUsageIsAnEstimate'),
    compatible('TestAC9AnAnswerWithoutUsageIsCountedAsAnEstimateNeverZero'),
  ),
)
