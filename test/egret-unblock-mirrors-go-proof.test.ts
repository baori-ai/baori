// @obligation AC-04
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const egret = (name: string): string => `internal/egret/${name}`
const conformance = (name: string): string => `internal/egret/conformance/${name}`
const chain = (name: string): string => `internal/egret/chain/${name}`
const road = (name: string): string => `internal/egret/road/${name}`
const peers = (name: string): string => `internal/peers/${name}`

void test(
  'AC-04: ObservedState Valid and observed-state.json agree on the server origin, name, environments and failed code',
  goProof(egret('TestAC04ObservedStateIdentityMirrorsTheContract')),
)

void test(
  'AC-04: the server identity sample reads back valid and an origin with a path is refused',
  goProof(egret('TestAC04ObservedSamplesReadBack')),
)

void test(
  'AC-04: EnrolRequest Valid agrees with every enrol-request fixture and the schema',
  goProof(egret('TestAC04EnrolRequestMirrorsItsFixtures')),
)

void test(
  'AC-04: an enrol request carries server_origin and server_name and refuses a hostile origin',
  goProof(egret('TestAC04EnrolRequestCarriesOriginAndName')),
)

void test(
  'AC-04: the new observed-state and sync-reply samples round-trip through the Go types',
  goProof(conformance('TestAC04TheNewSamplesRoundTripThroughTheGoTypes')),
)

void test(
  'AC-04: the Go types match the protocol schemas again',
  goProof(conformance('TestGoTypesMatchProtocolSchemas')),
)

void test(
  'AC-04: the config and location route codes equal their OpenAPI refusals',
  goProof(chain('TestAC04ConfigAndLocationRoutesEqualTheirOpenAPIRefusals')),
)

void test(
  'AC-04: the compare and samples routes answer the view-link refusals',
  goProof(chain('TestAC04CompareAndSamplesRoutesAnswerTheViewLinkRefusals')),
)

void test(
  'AC-04: every new route code has one plain sentence',
  goProof(chain('TestAC04EveryUnblockCodeHasOnePlainSentence')),
)

void test(
  'AC-04: the config and attach routes check their path environment',
  goProof(chain('TestAC04NewRoutePathsAreChecked')),
)

void test(
  'AC-04: the road OnRefuse hook receives every road refusal code',
  goProof(road('TestAC04OnRefuseReceivesEveryRoadRefusalCode')),
)

void test(
  'AC-04: the road OnRefuse hook receives the codes refuseErr answers',
  goProof(road('TestAC04OnRefuseReceivesTheCodesRefuseErrAnswers')),
)

void test(
  'AC-04: the road OnRefuse hook receives a refusal the body limit wrote',
  goProof(road('TestAC04OnRefuseReceivesARefusalTheBodyLimitWrote')),
)

void test(
  'AC-04: an unset road OnRefuse hook changes nothing',
  goProof(road('TestAC04AnUnsetOnRefuseChangesNothing')),
)

void test(
  'AC-04: a body the road OnRefuse hook passes on is never served as HTML',
  goProof(road('TestAC04ABodyTheHookPassesIsNeverServedAsHTML')),
)

void test(
  'AC-04: a road reply whose handler named no type is never served as HTML',
  goProof(chain('TestAC04ARoadReplyIsNeverServedAsHTML')),
)

void test(
  'AC-04: a peer reply whose front door named no type is never served as HTML',
  goProof(peers('TestAC04APeerReplyIsNeverServedAsHTML')),
)
