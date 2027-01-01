import { test } from 'node:test'

import { goProof, optInProof } from './go-proofs/runner.js'

const engine = (name: string): string => `internal/engine/${name}`
const everyStore = [
  'internal/store/memory/TestStoreConformanceOnTheMemoryStore',
  'internal/store/embedded/TestAC1StoreConformanceOnTheEmbeddedStore',
  'internal/store/postgres/TestAC1AC22StoreConformanceOnPostgres',
]

void test(
  'AC-31: a write done before a crash is sent once and its run completes',
  goProof(engine('TestAWriteDoneBeforeACrashIsSentOnceAndItsRunCompletes')),
)

void test(
  'AC-32: every store gives one send and the kept answer after a crash and a reopen',
  optInProof(...everyStore),
)

void test(
  'AC-32: a write done before a crash is sent once on the memory store and on the stores that keep rows in SQL',
  goProof(engine('TestAWriteDoneBeforeACrashIsSentOnceAndItsRunCompletes')),
)

void test(
  'AC-33: a replayed answer keeps its trust, its cost and its ticket',
  goProof(
    engine('TestAReplayedAnswerStaysUntrustedAndItsCostIsCountedOnce'),
    engine('TestAReplayedSlowWriteWaitsOnItsOwnTicketUnderTheSameOperation'),
    engine('TestAnAnswerAnOlderGuardKeptWithoutItsTrustComesBackUntrusted'),
  ),
)

void test(
  'AC-34: a done write is replayed only for its own run, path and input',
  goProof(engine('TestADoneWriteIsReplayedOnlyForItsOwnRunPathAndInput')),
)

void test(
  'AC-35: a done write with no kept answer parks, and a person settles it',
  goProof(
    engine('TestADoneWriteWithNoKeptAnswerParksAndAPersonGivesItsOutput'),
    engine('TestADoneWriteAPersonSaysDidNotHappenIsStillNeverSentAgain'),
  ),
)

void test(
  'AC-36: erasing a run, a subject or a case leaves no kept answer in any store',
  optInProof(...everyStore),
)

void test(
  'AC-37: a slow write past its ticket deadline is sent again',
  goProof(engine('TestASlowWritePastItsTicketDeadlineIsSentAgainAfterAReplay')),
)

void test(
  'AC-38: a lost answer the tool finds done completes the run with one send',
  goProof(
    engine('TestALostAnswerTheToolFindsDoneCompletesTheRunWithOneSend'),
    engine('TestTheToolIsAskedOnlyAfterTheSameIdRetry'),
  ),
)

void test(
  'AC-39: a lost answer the tool cannot settle parks the run and opens no fallback',
  goProof(engine('TestALostAnswerTheToolCannotSettleParksTheRunAndOpensNoFallback')),
)

void test(
  'AC-40: a step that declares no reconcile is not asked and its run parks',
  goProof(
    engine('TestAStepThatDeclaresNoReconcileIsNotAsked'),
    engine('TestALiveConnectorWriteParksWithoutAskingTheWorker'),
  ),
)

void test(
  'AC-41: a crash right after reconcile replays the answer and asks no more',
  goProof(engine('TestACrashRightAfterReconcileReplaysTheAnswerAndAsksNoMore')),
)
