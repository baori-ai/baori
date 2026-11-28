// @obligation AC-33
// @obligation AC-34
// @obligation LW-13
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const builder = (name: string): string => `internal/egret/builder/${name}`
const engine = (name: string): string => `internal/egret/engine/${name}`

void test(
  'AC-33: a host that answers on the build network refuses the build before any source goes in',
  goProof(builder('TestAC33AHostThatAnswersOnTheBuildNetworkRefusesTheBuildBeforeAnySourceGoesIn')),
)

void test(
  'AC-33: the build network asks for gateway isolation where the engine accepts it',
  goProof(engine('TestAC33CreateNetworkAsksForGatewayIsolationWhereTheEngineAcceptsIt')),
)

void test(
  'AC-33: the gateways of both address families are read from the network',
  goProof(engine('TestAC33GatewaysReadsBothAddressFamilies')),
)

void test(
  'AC-34: refused or silent probes let the build go on and a probe that cannot finish refuses',
  goProof(builder('TestAC34RefusedOrSilentProbesLetTheBuildGoOnAndAProbeThatCannotFinishRefuses')),
)

void test(
  'AC-34: the sandbox probe reads what the container found and fails closed on a gap',
  goProof(builder('TestAC34TheSandboxProbeReadsWhatTheContainerFoundAndFailsClosedOnAGap')),
)

void test(
  'AC-34: the builder own check probes every gateway from the sandbox and refuses on a gap',
  goProof(builder('TestAC34TheBuildersOwnCheckProbesEveryGatewayFromTheSandbox')),
)
