// @obligation AC-4
// @obligation AC-5
// @obligation AC-6
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const boot = (name: string): string => `cmd/bootstrap/${name}`

void test(
  'AC-4: a valid console address reaches serve and wake and unset adds nothing',
  goProof(boot('TestAC4AValidConsoleAddressReachesServeAndWakeAndUnsetAddsNothing')),
)

void test(
  'AC-4: a bad console address stops boot naming the setting',
  goProof(boot('TestAC4ABadConsoleAddressStopsBootNamingTheSetting')),
)

void test(
  'AC-5: the worker address follows BAORI_WORKER_PORT and unset means the default',
  goProof(boot('TestAC5TheWorkerAddressFollowsBaoriWorkerPortAndUnsetMeansTheDefault')),
)

void test(
  'AC-5: a port outside 0 to 65535 stops boot naming the setting',
  goProof(boot('TestAC5APortOutsideZeroToSixtyFiveThousandStopsBootNamingTheSetting')),
)

void test(
  'AC-6: a stale port file is removed and the fresh port is trusted',
  goProof(boot('TestAC6AStalePortFileIsRemovedAndTheWorkersFreshPortIsTrusted')),
)

void test(
  'AC-6: a missing port file fails boot naming the file',
  goProof(boot('TestAC6AMissingPortFileFailsBootNamingTheFile')),
)

void test(
  'AC-6: only an integer from 1 to 65535 is trusted from the port file',
  goProof(boot('TestAC6OnlyAnIntegerFromOneToSixtyFiveThousandIsTrustedFromThePortFile')),
)
