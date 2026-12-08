// @obligation AC-35
// @obligation AC-36
// @obligation AC-37
// @obligation AC-38
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const transit = (name: string): string => `internal/cryptojob/transit/${name}`
const fence = (name: string): string => `internal/connections/${name}`

void test(
  'AC-35: a Baori connection fails when the other side offers only TLS 1.2, on the client and the listener',
  goProof(transit('TestAC35ABaoriConnectionFailsWhenTheOtherSideOffersOnlyTLS12')),
)

void test(
  'AC-35: a peer transport built through the Baori fence fails against a TLS 1.2-only peer',
  goProof(fence('TestAC35ABaoriTransportFailsAgainstATLS12OnlyPeer')),
)

void test(
  'AC-36: a Baori connection agrees TLS 1.3 and X25519MLKEM768, read from the connection state',
  goProof(transit('TestAC36ABaoriConnectionAgreesTLS13AndX25519MLKEM768')),
)

void test(
  'AC-36: the Baori fence transport agrees TLS 1.3 and X25519MLKEM768 and records it',
  goProof(fence('TestAC36ABaoriTransportAgreesTLS13AndX25519MLKEM768')),
)

void test(
  'AC-37: GODEBUG=tlsmlkem=0 stops start-up before listening, in one sentence naming the setting',
  goProof(transit('TestAC37GODEBUGTlsmlkemOffStopsStartUpBeforeListening')),
)

void test(
  'AC-37: the start-up check reads the environment, go.mod godebug and //go:debug settings',
  goProof(transit('TestAC37CheckReadsEveryPlaceGODEBUGIsSet')),
)

void test(
  'AC-38: a vendor on TLS 1.2 works and is recorded as "TLS 1.2, no post-quantum"',
  goProof(transit('TestAC38AVendorOnTLS12WorksAndIsRecordedAsNoPostQuantum')),
)

void test(
  'AC-38: a connector call to a TLS 1.2 vendor works through the fence and is recorded',
  goProof(fence('TestAC38AConnectorCallToATLS12VendorWorksAndIsRecorded')),
)
