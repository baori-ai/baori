// @obligation AC-90
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const connector = (name: string): string => `cmd/connector/${name}`

void test(
  'AC-90: a signed config version is applied through the served road and a resend is already applied',
  goProof(
    connector(
      'TestAC90ASignedConfigVersionIsAppliedThroughTheServedRoadAndAResendIsAlreadyApplied',
    ),
  ),
)

void test(
  'AC-90: a refused config version reaches the next observed state with its code',
  goProof(connector('TestAC90ARefusedConfigVersionReachesTheNextObservedStateWithItsCode')),
)

void test(
  'AC-90: a statement for another server is refused and one for this server applies',
  goProof(connector('TestAC90AStatementForAnotherServerIsRefusedAndOneForThisServerApplies')),
)

void test(
  'AC-90: the location, comparison and samples routes answer through the mounted mux',
  goProof(connector('TestAC90TheLocationComparisonAndSamplesRoutesAnswerThroughTheMountedMux')),
)

void test(
  'AC-90: a desired state a stored CI key signed passes the signers on the served route',
  goProof(connector('TestAC90ADesiredStateAStoredCIKeySignedPassesTheSignersOnTheServedRoute')),
)

void test(
  'AC-90: every chain route is mounted from the one route list',
  goProof(connector('TestAC90EveryChainRouteIsMountedFromTheOneRouteList')),
)

void test(
  'AC-90: the served connector enrols and syncs its identity and hands relayed licences to the renewer',
  goProof(
    connector(
      'TestAC90TheServedConnectorEnrolsAndSyncsItsIdentityAndHandsRelayedLicencesToTheRenewer',
    ),
  ),
)

void test(
  'AC-90: the location driver and the owner mark come from the settings',
  goProof(connector('TestAC90TheLocationDriverAndTheOwnerMarkComeFromTheSettings')),
)
