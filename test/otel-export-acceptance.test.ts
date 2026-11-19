import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const telemetry = (name: string): string => `internal/telemetry/${name}`
const storewire = (name: string): string => `cmd/guard/storewire/${name}`

void test(
  'AC-10: a finished run reaches the collector fixture as one trace in the GenAI conventions',
  goProof(telemetry('TestAC10ARunThatEndsSendsOneTraceWithItsSpansInTheGenAIConventions')),
)

void test(
  'AC-11: with captureContent off no sentinel leaves, and with it on content stays in its attributes',
  goProof(
    telemetry('TestAC11WithCaptureContentOnContentAppearsOnlyInTheContentAttributes'),
    telemetry('TestAC12NoCanaryLeavesInAnyExportedByteWithCaptureContentOff'),
  ),
)

void test(
  'AC-12: no planted canary is found in any exported byte or log line',
  goProof(
    telemetry('TestAC12NoCanaryLeavesInAnyExportedByteWithCaptureContentOff'),
    telemetry('TestFR23AFailedRunCarriesItsCatalogCodeOnlyAsItsStatus'),
  ),
)

void test(
  'AC-13: a 503 with Retry-After is retried 4 times on a fake clock, then dropped, and the run ends',
  goProof(telemetry('TestAC13ARefusingCollectorIsRetriedFourTimesThenDroppedAndTheRunStillEnds')),
)

void test(
  'AC-14: with no OpenTelemetry connection nothing is sent and no socket is opened',
  goProof(storewire('TestAC14WithNoOTLPConnectionTheStoreIsNotWrappedAndNothingIsSent')),
)

void test(
  'AC-15: a 200 with rejected spans logs one partial drop and resends nothing',
  goProof(telemetry('TestAC15APartialSuccessIsLoggedOnceAndNotResent')),
)

void test(
  'AC-16: run.started keeps the run input only when the agent captures content',
  goProof(engine('TestAC16RunStartedKeepsTheInputOnlyWhenTheAgentCapturesContent')),
)

void test(
  'AC-17: the collector auth header reaches only the declared collector and no span or log',
  goProof(
    storewire('TestAC17TheCollectorHeaderReachesOnlyTheDeclaredCollector'),
    telemetry('TestAC17TheCollectorHeaderIsSentAndAppearsInNoSpanOrLog'),
  ),
)

void test(
  'AC-20: the stop flush ends within its bound and drops the rest with one log line',
  goProof(
    telemetry('TestAC20StoppingFlushesWithinItsBoundAndDropsTheRestWithOneLine'),
    telemetry('TestABrokenCollectorNeverHoldsTheStopPastItsBound'),
  ),
)

void test(
  'AC-21: a same-machine collector is reached at its exact host and port, another port refused',
  goProof(
    storewire('TestAC21ACollectorOnThisMachineIsReachedAtItsExactHostAndPort'),
    'internal/connections/TestAC21ASameMachineServerIsReachedOnlyWhenItsConnectionAllowsIt',
  ),
)

function engine(name: string): string {
  return `internal/engine/${name}`
}
