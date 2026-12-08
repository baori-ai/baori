import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const memoryDriver = 'internal/memory/fake/TestMemoryConformanceDriverChecksOnTheFake/'
const knowledgeDriver = 'internal/knowledge/fake/TestKnowledgeConformanceDriverChecksOnTheFake/'
const knowledgeGuard = 'internal/knowledge/fake/TestKnowledgeConformanceGuardChecksOnTheFake/'
const engine = 'internal/engine/'

void test(
  "AC-6: memory driver check 3, two tenants never see each other's records",
  goProof(`${memoryDriver}3_two_tenants_never_see_each_other's_records`),
)

void test(
  'AC-8: memory driver check 5, list subject returns everything about it in its tenant only',
  goProof(`${memoryDriver}5_list_subject_returns_everything_about_it_in_its_tenant_only`),
)

void test(
  'AC-10: memory driver check 7, count is correct per memory and per tenant',
  goProof(`${memoryDriver}7_count_is_correct_per_memory_and_per_tenant`),
)

void test(
  'AC-26: knowledge driver check 4, delete subject removes its documents in its tenant only',
  goProof(`${knowledgeDriver}4_delete_subject_removes_every_document_about_it_in_its_tenant_only`),
)

void test(
  'AC-41: knowledge guard check 9, embeddings only in the guard and no key in the worker',
  goProof(
    `${knowledgeGuard}9_embeddings_are_made_only_by_the_guard_and_the_worker_never_holds_a_key`,
  ),
)

void test(
  'AC-42: knowledge guard check 10, knowledge.searched carries passage ids and versions only',
  goProof(
    `${knowledgeGuard}10_a_search_event_carries_passage_ids_and_versions,_never_text_and_never_a_subject_id`,
    'internal/engine/knowledgestep/TestKnowledgeGuard10KnowledgeSearchedCarriesPassageIDsAndVersionsOnly',
  ),
)

void test(
  'AC-43: knowledge guard check 11, a document deleted from its folder is not found after reading in',
  goProof(
    `${knowledgeGuard}11_a_document_deleted_at_its_source_is_not_found_after_the_next_sync`,
    'internal/engine/knowledgestep/TestKnowledgeGuard11ADocumentDeletedFromItsFolderIsNotFoundAfterReadingInAgain',
  ),
)

void test(
  'AC-44: knowledge guard check 12, a changed embedding model without a planned re-read is refused',
  goProof(`${knowledgeGuard}12_a_changed_embedding_model_without_a_planned_re-read_is_refused`),
)

void test(
  'AC-45: knowledge guard check 13, no search without the grant and no write by an agent',
  goProof(
    `${knowledgeGuard}13_a_flow_without_the_grant_cannot_search_the_set_and_no_agent_can_write_to_it`,
    `${engine}TestKnowledgeGuard13ARunWithoutTheReadGrantIsRefused`,
  ),
)

void test(
  "AC-46: knowledge guard check 14, erase removes the subject's documents",
  goProof(
    `${knowledgeGuard}14_erase_removes_the_subject's_documents`,
    'internal/subjects/TestMemoryGuard9KnowledgeGuard14EraseRemovesRecordsRunContentAndDocumentsThenMarks',
  ),
)

void test(
  'AC-47: knowledge guard check 15, shaping off gives the unshaped passages within budget',
  goProof(
    `${knowledgeGuard}15_with_model_shaping_off_the_output_is_the_original_passages,_in_budget,_with_their_sources`,
  ),
)

void test(
  'AC-70: fakes keep memory under a session key and live refuses a personal memory without the key',
  goProof(
    'cmd/guard/TestMemoryFakesKeepsMemoryForTheSessionUnderASessionKey',
    'cmd/guard/TestAc70LiveWithNoKeyHasNoSealerAndSaysTheLiveStoreArrivesInRun2',
    'cmd/guard/TestAc70LiveSealsUnderTheStoredMemoryKeyAndDigestsWithTheKeyDerivedFromBAORIMEMORYKEY',
    `${engine}TestAc70LiveModeRefusesAtLoadAPersonalMemoryWhileBAORIMEMORYKEYIsUnset`,
    'internal/engine/memorystep/TestAc70APersonalMemoryWithNoKeyIsRefusedNamingTheKeyAndTheFix',
    'internal/engine/memorystep/TestAc70AStoreWithNoDriverFailsTheLineWithItsOwnSentence',
  ),
)

void test(
  'AC-71: a failing remember after the reply with orContinue sends the reply once and ends done',
  goProof(
    `${engine}TestAc71ARememberAfterTheReplyWithOrContinueThatFailsSendsTheReplyOnceAndEndsDone`,
  ),
)

void test(
  'AC-72: an unreachable recall fails the run after its retries, and orContinue carries it on',
  goProof(
    `${engine}TestAc72ARecallWhoseStoreStaysUnreachableFailsTheRunAndNeverGivesDefaults`,
    `${engine}TestAc72ARecallWithOrContinueCarriesTheRunOnWhenItsStoreIsUnreachable`,
  ),
)

void test(
  'AC-73: a record sealed under another key fails the recall and is not overwritten',
  goProof(`${engine}TestAc73ARecordSealedUnderAnotherKeyFailsTheRecallAndIsNotOverwritten`),
)

void test(
  'AC-74: a failing knowledge driver fails the search and is never an empty result',
  goProof(
    'internal/knowledge/TestKnowledgeAFailingDriverFailsTheSearchAndIsNeverAnEmptyResult',
    'internal/engine/knowledgestep/TestKnowledgeAFailingDriverFailsTheStepAndIsNeverAnEmptyResult',
  ),
)

void test(
  'AC-69: show and erase refuse a key without operator and audit each run by the digest only',
  goProof(
    'internal/server/TestAc69ShowAndEraseRefuseANonAdminKeyAndAuditEachRunByTheDigestOnly',
    'internal/subjects/TestMemoryRule13OnlyAFullAccessCallerReachesShowOrErase',
  ),
)

void test(
  'AC-78: a memory or knowledge driver of an unknown wire version is refused with a sentence',
  goProof(
    'internal/memory/wire/TestAc78ADriverOfAnotherWireVersionIsRefusedWithASentence',
    'internal/knowledge/wire/TestAc78AKnowledgeDriverOfAnotherVersionOrWithoutWordsIsRefused',
  ),
)

void test(
  'AC-79: a ciphertext moved to another record or key fails to open',
  goProof('internal/memory/TestMemoryRuleCAChangedKeyOrAMovedValueFailsAndNamesOnlyTheDigest'),
)

void test(
  'AC-82: the Go plan reader refuses an unknown step kind with a sentence',
  goProof('internal/plan/TestAc82TheReaderRefusesAStepKindTheContractDoesNotHave'),
)

void test(
  'tech debt TD-01M78JRK7D7DTW6N4B8BVQ41AN: with shaping off a search gives the unshaped passages, run 2 adds shaping on',
  goProof(
    `${knowledgeGuard}15_with_model_shaping_off_the_output_is_the_original_passages,_in_budget,_with_their_sources`,
  ),
)

// @obligation AC-41
void test(
  'check 15 holds with shaping on',
  goProof(
    `${knowledgeGuard}15_with_model_shaping_on_the_output_fits_the_budget,_is_shaped,_lists_its_sources_and_keeps_the_originals`,
  ),
)

void test(
  'AC-58: the shop refund in live mode recalls, searches and finishes on the durable store',
  goProof(`${engine}TestAc58TheShopRefundInLiveModeRecallsSearchesAndFinishesOnTheDurableStore`),
)

void test(
  'AC-49: demo 1 check 2, a second ticket gives the draft the note and takes the second contact path',
  goProof(
    `${engine}TestAc49Demo1Check2ASecondTicketGivesTheDraftTheNoteAndTakesTheSecondContactPath`,
  ),
)

void test(
  'AC-50: demo 1 check 3, another customer sees nothing of the first',
  goProof(`${engine}TestAc50Demo1Check3AnotherCustomerSeesNothingOfTheFirst`),
)

void test(
  'AC-51: demo 1 check 4, on fakes the flow passes with the fake memory and writes nothing real',
  goProof(`${engine}TestAc51Demo1Check4OnFakesTheFlowPassesWithTheFakeMemoryAndWritesNothingReal`),
)

void test(
  'AC-52: demo 1 check 6, erase gives the defaults, drops the runs, marks and spares the other tenant',
  goProof(
    `${engine}TestAc52Demo1Check6EraseGivesTheDefaultsDropsTheRunsMarksAndSparesTheOtherTenant`,
  ),
)

void test(
  'AC-54: demo 2 check 1, fakes reads the five policy documents in with no key',
  goProof(`${engine}TestAc54Demo2Check1FakesReadsTheFivePolicyDocumentsInWithNoKey`),
)

void test(
  'AC-55: demo 2 check 2, worn shoes find the returns passage with its address and source, and the reply cites it',
  goProof(`${engine}TestAc55Demo2Check2WornShoesFindTheReturnsPassageAndTheReplyCitesIt`),
)

void test(
  'AC-56: demo 2 check 3, Belgium finds nothing and the flow hands over with no reply',
  goProof(`${engine}TestAc56Demo2Check3BelgiumFindsNothingAndTheFlowHandsOverWithNoReply`),
)

void test(
  'AC-57: demo 2 check 4, a planted instruction is found as text and no refund is called',
  goProof(`${engine}TestAc57Demo2Check4APlantedInstructionIsFoundAsTextAndNoRefundIsCalled`),
)

void test(
  'AC-58: demo 2 check 5, on fakes the folder is searched by words and no model is called',
  goProof(`${engine}TestAc58Demo2Check5OnFakesTheFolderIsSearchedByWordsAndNoModelIsCalled`),
)

void test(
  'AC-60: the story keeps the subject id and the personal value out of events and logs, and the sealed child never sees the key or the tenant',
  goProof(
    `${engine}TestAc60TheStoryKeepsTheSubjectIDAndThePersonalValueOutOfEventsAndLogsAndTheChildNeverSeesTheKey`,
    `${engine}hidden/TestAc60APersonalValueAMemoryLineRecallsOrRemembersIsHiddenInEveryLaterEventAndLogLine`,
  ),
)
