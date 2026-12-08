// @obligation AC-39
// @obligation AC-40
// @obligation AC-41
// @obligation AC-42
// @obligation AC-43
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const agree = (name: string): string => `internal/cryptojob/version/${name}`
const peers = (name: string): string => `internal/peers/${name}`
const exchange = (name: string): string => `internal/callers/egret/${name}`

void test(
  'AC-39: two servers on the same suite version agree on it',
  goProof(agree('TestAC39TwoServersOnTheSameVersionAgreeOnIt')),
)

void test(
  'AC-39: a call between agents carries the suite and the reply agrees on it',
  goProof(peers('TestAC39ACallCarriesTheSuiteAndTheReplyAgreesOnIt')),
)

void test(
  'AC-39: the exchange with Egret carries the suite the connector speaks',
  goProof(exchange('TestAC39TheExchangeCarriesTheSuiteTheConnectorSpeaks')),
)

void test(
  'AC-40: a newer and an older server agree on the older version',
  goProof(agree('TestAC40ANewerAndAnOlderServerAgreeOnTheOlder')),
)

void test(
  'AC-40: a call from a newer server is taken on the older version',
  goProof(peers('TestAC40ACallFromANewerServerIsTakenOnTheOlderVersion')),
)

void test(
  'AC-40: an exchange from a newer connector is taken on the older version',
  goProof(exchange('TestAC40AnExchangeFromANewerConnectorIsTakenOnTheOlderVersion')),
)

void test(
  'AC-41: a below-floor or missing version is refused with one sentence naming the fix',
  goProof(agree('TestAC41ABelowFloorOrMissingVersionIsRefusedWithOneSentence')),
)

void test(
  'AC-41: a call with a below-floor or missing suite is refused and logged on both sides',
  goProof(peers('TestAC41ABelowFloorOrMissingSuiteIsRefusedAndLoggedOnBothSides')),
)

void test(
  'AC-41: an exchange below the floor or with no suite is refused',
  goProof(exchange('TestAC41AnExchangeBelowTheFloorOrWithNoSuiteIsRefused')),
)

void test(
  'AC-42: changing the suite of a call or its reply in transit breaks the signature',
  goProof(peers('TestAC42ChangingTheSuiteInTransitBreaksTheSignature')),
)

void test(
  'AC-42: changing the suite of an exchange in transit breaks the signature',
  goProof(exchange('TestAC42ChangingTheSuiteOfAnExchangeInTransitBreaksTheSignature')),
)

void test(
  "AC-43: the floor is the receiver's own and never the sender's",
  goProof(agree('TestAC43TheFloorIsTheReceiversOwnAndNeverTheSenders')),
)

void test(
  'AC-43: the wire carries no floor, so a call is judged by the receiver’s own floor',
  goProof(peers('TestAC43TheWireCarriesNoFloorSoTheReceiverUsesItsOwn')),
)
