import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const syncs = 'internal/knowledge/syncs/'

void test(
  'AC-24: knowledge:sync is a run of agent knowledge:<set> with its for each step, and a schedule counts on its own knowledge:<set> line',
  goProof(
    `${syncs}TestAC24AnAppliedSyncIsARunOfKnowledgeSetWithItsForEachStepAndItsRunID`,
    `${syncs}TestAC24AScheduledSyncCountsOnItsOwnKnowledgeSetLineInTheMonthSpendTable`,
  ),
)
void test(
  'AC-25: a scheduled sync with no money left spends nothing and its documents wait searchable by words',
  goProof(
    `${syncs}TestAC25AScheduledSyncWithNoYesSpendsNothingAndItsDocumentsWaitSearchableByWords`,
  ),
)
void test(
  'AC-36: a sync already running refuses a second start with a sentence naming the running run',
  goProof(`${syncs}TestAC36ASyncAlreadyRunningRefusesASecondStartNamingTheRunningRun`),
)
