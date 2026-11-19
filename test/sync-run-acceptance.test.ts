import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const syncs = 'internal/knowledge/syncs/'
const knowledge = 'internal/knowledge/'
const guard = 'cmd/guard/'
const engine = 'internal/engine/'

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
void test(
  'AC-6: a knowledge sync interrupted part way resumes from its bookmark with the same knowledge and no document written twice (acceptance 20)',
  goProof(
    `${syncs}TestAC6Acceptance20ASyncRunWhoseGuardDiedGoesOnFromItsCheckpointWithNoDocumentWrittenTwice`,
    `${syncs}TestAC6ASyncServiceOwnsOnlySyncRunsAndEndsOneItCannotResumeFailed`,
    `${knowledge}TestAC6ASyncInterruptedPartWayResumesFromItsBookmarkWithTheSameKnowledgeAndNoDocumentWrittenTwice`,
    `${knowledge}TestAC6AFolderIsReadPageByPageFromABookmarkInTheOrderItIsWalked`,
    `${knowledge}TestAC6ASyncLoopFailsVisiblyOnABadBookmarkAStoreThatIsDownAndARefusedDelete`,
  ),
)
void test(
  'AC-6: acceptance 20, a sync over a large test source runs as a for each run with checkpoints, survives a forced restart of the guard and shows on the living view with its budget line',
  goProof(
    `${guard}TestAC6Acceptance20ALargeSyncIsAForEachRunWithCheckpointsThatSurvivesAForcedRestart`,
    `${engine}TestAC6Acceptance20ARunAnotherPartOfTheGuardOwnsIsHandedToItWhenFoundRunning`,
  ),
)
