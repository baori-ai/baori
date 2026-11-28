// @obligation AC-1
// @obligation LW-00
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const wakes = (name: string): string => `internal/wakes/${name}`
const signing = (name: string): string => `internal/signing/${name}`

void test(
  'AC-1: a keyed sweep wake runs its handler by name, the longest prefix winning, and nothing else',
  goProof(wakes('TestAC1AKeyedSweepWakeRunsItsHandlerByNameAndNothingElse')),
)

void test(
  'AC-1: a keyed handler that fails fails the wake, and with no keyed map a wake sweeps as before',
  goProof(wakes('TestAC1AKeyedHandlerThatFailsFailsTheWakeAndNoKeyedMapSweepsAsBefore')),
)

void test(
  'AC-1: a delivery wake is named deliver-<run>-<attempt> and parses',
  goProof(wakes('TestAC1ADeliveryWakeIsNamedDeliverRunAttempt')),
)

void test(
  'AC-1: a delivery wake name reads back its run and attempt only',
  goProof(wakes('TestAC1ADeliveryWakeNameReadsBackItsRunAndAttemptOnly')),
)

void test(
  'AC-1: the entries table gives a declared delivery by exact name only',
  goProof(wakes('TestAC1EntriesGiveADeclaredDeliveryByExactNameOnly')),
)

void test(
  'AC-1: entries with no deliveries find none, and an http delivery url does not parse',
  goProof(wakes('TestAC1EntriesWithNoDeliveriesFindNoneAndAnHTTPURLDoesNotParse')),
)

void test(
  'AC-1: the delivery id is stable per run and address',
  goProof(wakes('TestAC1TheDeliveryIDIsStablePerRunAndAddress')),
)

void test(
  'AC-1: the run carries its delivery in its JSON, and none when not asked',
  goProof(wakes('TestAC1TheRunCarriesItsDeliveryInItsJSONAndNoneWhenNotAsked')),
)

void test(
  'AC-1: the fence transport ignores the proxy and refuses loopback',
  goProof(wakes('TestAC1TheFenceTransportIgnoresTheProxyAndRefusesLoopback')),
)

void test(
  'AC-1: signing.Sign makes what Verify checks, within the window only',
  goProof(signing('TestAC1SignMakesWhatVerifyChecksWithinTheWindowOnly')),
)

void test(
  'AC-1: every attempt is signed afresh with its own timestamp and the same delivery id',
  goProof(signing('TestAC1EveryAttemptIsSignedAfreshWithItsOwnTimestamp')),
)

void test(
  'AC-1: Start records the delivery address on the run, and none when not asked',
  goProof('internal/engine/TestAC1StartRecordsTheDeliveryAddressOnTheRunAndNoneWhenNotAsked'),
)

void test(
  'AC-1: the deploy agent image flags parse',
  goProof('cmd/deploy/TestAC1TheAgentImageFlagsParse'),
)

void test(
  'AC-1: deploy agent image flags that do not go together are refused',
  goProof('cmd/deploy/TestAC1AgentImageFlagsThatDoNotGoTogetherAreRefused'),
)

void test(
  'AC-1: the deploy result carries pin and pushed, and the payload binds the runtime digest',
  goProof('cmd/deploy/TestAC1TheResultCarriesPinAndPushedAndThePayloadBindsTheRuntimeDigest'),
)
