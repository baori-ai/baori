import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { goProof } from './go-proofs/runner.js'

void test(
  'AC-1: a rebinding host is dialled only at the pinned public address',
  goProof(
    'internal/connections/TestAC1ARebindingHostIsDialledOnlyAtThePinnedPublicAddressFromOneLookup',
  ),
)

void test(
  'AC-2: every address off the public internet is refused before a byte is sent',
  goProof(
    'internal/connections/TestAC2EveryAddressOffThePublicInternetIsRefusedBeforeAByteIsSent',
    'internal/connections/TestAC2AHostThatDoesNotResolveIsRefusedBeforeAnythingIsSent',
  ),
)

void test(
  'AC-3: plain http or an undeclared port is refused with the fence sentence',
  goProof(
    'internal/connections/TestAC3AnUndeclaredPortOrPlainHTTPIsRefusedAndADeclaredPortIsReached',
    'internal/connections/TestAC3AnMCPConnectionUsesItsOwnAddressSchemeAndPort',
  ),
)

void test(
  'AC-4: a redirect to a second host fails the step and that host gets nothing',
  goProof('internal/connector/TestAC4ARedirectIsRefusedAndTheSecondHostGetsNothing'),
)

void test(
  'AC-5: the size cap takes exactly N bytes and refuses more, stated or streamed',
  goProof(
    'internal/connections/TestAC5TheCapAcceptsExactlyNBytesAndRefusesMoreStatedOrStreamed',
    'internal/connector/TestAC5AnAnswerPastTheCapIsRefusedWithTheSizeSentence',
  ),
)

void test(
  'AC-6: an oversized failure reflecting the key carries neither body nor header',
  goProof(
    'internal/connector/TestAC6AnOversizedFailureThatReflectsTheKeyCarriesNeitherBodyNorHeader',
  ),
)

void test(
  'AC-7: an answer at 45s under a 60s deadline finishes with the plan deadline on the request',
  goProof(
    'internal/connector/TestAC7AnAnswerAt45sUnderA60sDeadlineFinishesWithTheDeadlineOnTheRequest',
    'internal/engine/TestAC7ALiveReadAnsweringAt45sUnderA60sStepTimeoutFinishes',
  ),
)

void test(
  'AC-8: an answer at 20s under a 10s deadline fails at 10s with the time limit sentence',
  goProof(
    'internal/connector/TestAC8AnAnswerAt20sUnderA10sDeadlineFailsAt10sWithTheTimeLimitSentence',
    'internal/engine/TestAC8ALiveReadAnsweringAt20sUnderA10sStepTimeoutFailsAt10sWithTheTimeLimit',
  ),
)

void test(
  'AC-9: the worker call follows the step deadline and still cuts at 30s with none',
  goProof(
    'internal/worker/TestAC9AWorkerAnsweringAt45sUnderA60sStepFinishesAndNoDeadlineStillCutsAt30s',
  ),
)

void test(
  'AC-10: a write with no mechanism that drops after executing parks as unknown, sent once',
  goProof(
    'internal/connector/TestAC10AWriteWithNoMechanismThatDropsAfterExecutingIsUnknownAndSentOnce',
    'internal/engine/TestAC10AC35ALiveWriteWithNoMechanismThatDropsParksAsUnknownAndIsSentOnce',
  ),
)

void test(
  'AC-11: a write whose dial is refused fails as known not sent',
  goProof('internal/connector/TestAC11AWriteWhoseDialIsRefusedFailsAsKnownNotSent'),
)

void test(
  'AC-12: an idempotent write retried executes once with one key and one body',
  goProof(
    'internal/connector/TestAC12AnIdempotentWriteRetriedTwiceExecutesOnceWithOneKeyAndOneBody',
  ),
)

void test(
  'AC-13: an idempotent write whose answer drops is asked once more and settles with the replay',
  goProof(
    'internal/engine/TestAC13ALiveIdempotentWriteWhoseAnswerDropsIsAskedOnceMoreAndSettlesWithTheReplay',
  ),
)

void test(
  'AC-14: an idempotent write whose re-ask also drops parks after two requests',
  goProof('internal/connector/TestAC14AnIdempotentWriteWhoseReaskAlsoDropsParksAfterTwoRequests'),
)

void test(
  'AC-16: a read waits as Retry-After says and a 400 is not retried',
  goProof('internal/connector/TestAC16AReadWaitsAsRetryAfterSaysAndA400IsNotRetried'),
)

void test(
  'AC-17: a read that keeps failing stops at the time limit with the redacted last failure',
  goProof(
    'internal/connector/TestAC17AReadThatKeepsFailingStopsAtTheTimeLimitWithTheRedactedLastFailure',
  ),
)

void test(
  'AC-18: an answer that fails the output schema fails the step with its sentence',
  goProof('internal/connector/TestAC18AnAnswerThatFailsTheOutputSchemaFailsTheStepWithItsSentence'),
)

void test(
  'AC-19: an approval-gated write sends nothing while waiting and once after the bound approval',
  goProof(
    'internal/engine/TestAC19AC20AnApprovalGatedWriteReachesTheVendorAndReadsTheKeyOnlyAfterTheBoundApproval',
    'internal/engine/TestAC19AC20ADeclinedApprovalSendsNothingAndReadsNoKey',
  ),
)

void test(
  'AC-20: the key is read zero times while waiting or denied and once after the bound approval',
  goProof(
    'internal/engine/TestAC19AC20AnApprovalGatedWriteReachesTheVendorAndReadsTheKeyOnlyAfterTheBoundApproval',
    'internal/engine/TestAC19AC20ADeclinedApprovalSendsNothingAndReadsNoKey',
  ),
)

void test(
  'AC-21: a step refused before authorization never reads the key',
  goProof('internal/engine/TestAC21AStepRefusedBeforeAuthorizationNeverReadsTheKey'),
)

void test(
  'AC-22: no live path puts the key in a record or a sentence',
  goProof('internal/connector/TestAC22NoPathPutsTheKeyInAnEventALogLineOrASentence'),
)

void test(
  'AC-23: a key in the query and an echoing vendor leave no key in any sentence',
  goProof(
    'internal/connector/TestAC23AKeyInTheQueryAndAnEchoingVendorLeaveNoKeyInAnySentenceOrRecord',
  ),
)

void test(
  'AC-24: a tool with a header parameter refuses with its one sentence and is never skipped',
  goProof(
    'internal/connector/TestAC24AToolWithAHeaderParameterRefusesWithItsSentenceAndReadsNoKey',
    'internal/connector/TestAC24AToolBuiltWithoutARequestOrOnAConnectionWithNoServerKeepsItsSentence',
    'internal/engine/grant/TestAC24AToolTheConnectorDoesNotExpressKeepsItsSentenceAndOneItExpressesRuns',
  ),
)

void test(
  'AC-25: the earlier unbuilt-tool acceptance passes unchanged',
  goProof(
    'internal/engine/grant/TestAc41AToolOfAnApiDescriptionOrAPackageIsRefusedLiveNamingItsConnection',
  ),
)

void test(
  'AC-26: a hostile path value stays in its segment or fails the step',
  goProof('internal/connector/TestAC26AHostilePathValueStaysInItsSegmentOrFailsTheStep'),
)

void test(
  'AC-27: the proxy of the environment receives nothing',
  goProof('internal/connections/TestAC27TheProxyOfTheEnvironmentReceivesNothing'),
)

void test(
  'AC-28: localhost is refused without the test-only switch and no connections key opens it',
  goProof(
    'internal/connections/TestAC28LocalhostIsRefusedWithoutTheTestOnlySwitchAndOpensWithIt',
    'internal/connections/TestAC28NoConnectionsFileKeyOpensLoopback',
  ),
)

void test(
  'AC-29: a settlement missing or mistyping a needed field is refused and stays parked',
  goProof(
    'internal/engine/TestAC29ASettlementWithoutTheNeededFieldOrWithAWrongTypeIsRefusedAndStaysParked',
    'internal/engine/answering/TestAC29ASettlementMissingOrWrongFieldsIsRefusedNamingExactlyThem',
  ),
)

void test(
  'AC-30: a later mapping reads the settled value',
  goProof(
    'internal/engine/TestAC30AC32AC33ASettledOutputIsReadLaterAndAuditedWithoutItsValuesAndNeverSent',
    'internal/engine/answering/TestAC30AC31AValidSettlementIsKeptAndANeedlessOneGivesNothing',
  ),
)

void test(
  'AC-31: a write whose output schema requires nothing settles as today',
  goProof(
    'internal/engine/answering/TestAC30AC31AValidSettlementIsKeptAndANeedlessOneGivesNothing',
  ),
)

void test(
  'AC-32: the settlement audit names who and when without the field values',
  goProof(
    'internal/engine/TestAC30AC32AC33ASettledOutputIsReadLaterAndAuditedWithoutItsValuesAndNeverSent',
  ),
)

void test(
  'AC-33: a settled write is never sent again',
  goProof(
    'internal/engine/TestAC30AC32AC33ASettledOutputIsReadLaterAndAuditedWithoutItsValuesAndNeverSent',
  ),
)

void test(
  'AC-34: the settle route answers 400 with the engine sentence',
  goProof(
    'internal/server/TestAC34ASettlementWhoseOutputFailsTheSchemaIsAnswered400WithTheEngineSentence',
  ),
)

void test(
  'AC-35: a live write parked as unknown waits for a person and is not retried',
  goProof(
    'internal/engine/TestAC10AC35ALiveWriteWithNoMechanismThatDropsParksAsUnknownAndIsSentOnce',
  ),
)

void test(
  'AC-39: the guard answers which tools a live run calls and why the others refuse',
  goProof(
    'internal/connector/TestAC39TheGuardSaysWhichToolsALiveRunCallsAndWhyTheOthersRefuse',
    'cmd/guard/TestAC39GuardToolsPrintsWhetherEachToolIsCalledLive',
  ),
)

void test(
  'AC-40: the guard reads a declared live policy and keeps the safe defaults otherwise',
  goProof(
    'internal/connections/TestAC40ADeclaredLivePolicyIsReadAndATimeoutNeverRunsPastTheCallersDeadline',
    'internal/connections/TestAC40ANConnectionWithNoLivePolicyKeepsTheSafeDefaults',
  ),
)

void test(
  'AC-42: a live call sends the pinned Stripe-Version',
  goProof('internal/connector/TestAReadIsCalledLiveFromItsRequestBlockSignedInWithTheKeyTakenOut'),
)

void test(
  'AC-43: a live call ends with one record naming its parts and no key, query or body',
  goProof('internal/connector/TestAC43ALiveCallEndsWithOneRecordNamingItsPartsAndNoKeyQueryOrBody'),
)

void test(
  'AC-44: an answer with ok false is a stated failure with its reason',
  goProof('internal/connector/TestAC44AnAnswerWithTheFailedFieldIsAStatedFailureWithItsReason'),
)

void test(
  'AC-50: each fixture behaviour has its own test',
  goProof(
    'internal/connector/vendortest/TestAC50ADroppedConnectionBeforeAndAfterExecuteAnswersNothing',
    'internal/connector/vendortest/TestAC50ARedirectAnswers302WithItsLocation',
    'internal/connector/vendortest/TestAC50AReplayedIdempotencyKeyExecutesOnceAndAnswersTheFirstResult',
    'internal/connector/vendortest/TestAC50ASlowAnswerArrivesAfterItsDelayOnFakeTime',
    'internal/connector/vendortest/TestAC50ASlowAnswerStopsWhenTheCallerGivesUp',
    'internal/connector/vendortest/TestAC50AnOversizedAndAChunkedBodyAreSentWholeAndAReflectedHeaderIsEchoed',
    'internal/connector/vendortest/TestAC50AnUnscriptedRequestExecutesAndIsRecordedWithItsHeaders',
    'internal/connector/vendortest/TestAC50TheRebindingResolverAnswersPublicThenLoopbackAndAClosedFixtureRefusesDials',
  ),
)

void test('AC-49: the root acceptance test runs the Go proofs under literal AC titles', () => {
  const text = readFileSync(fileURLToPath(import.meta.url), 'utf8')
  const titled = text.match(/void test\(\s*'AC-\d+: [^']+',\s*goProof\(/gu) ?? []
  assert.ok(titled.length >= 40, `only ${String(titled.length)} criteria run their Go proofs`)
})
