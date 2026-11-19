import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const folder = 'internal/runfolder/'
const index = 'internal/runfolder/index/'
const guard = 'cmd/guard/'

void test(
  'AC-11 AC-12: the guard regenerates INDEX.md from the run database as the run moves on, with per-step indexes for big runs (acceptance 8)',
  goProof(
    `${guard}TestAC11AC12TheGuardKeepsEachRunsIndexBesideTheStoreAsItsRecordSays`,
    `${index}TestAC11TheIndexIsBuiltFromTheRunDatabaseSortedByStep`,
    `${index}TestAC12ABigStepGetsItsOwnIndexAndTheTopIndexStaysWithinTheCap`,
    `${index}TestAC12ATopIndexOfManyStepsIsCutAtTheCapWithALineSayingSo`,
  ),
)
void test(
  'AC-11: a secret planted in a step reaches no file of the run folder, INDEX.md, working files and NOTES.md included (acceptance 8)',
  goProof(
    `${guard}TestAC11ASecretTheGuardReadIsInNoFileOfTheRunsFolderAndTheAgentKeepsItsNotes`,
    `${folder}TestAC11ASecretPlantedInAStepIsInNoFileOfTheRunsFolderSealedOrNot`,
    'internal/secrets/TestAC11ValuesGivesEveryValueReadARotatedOneIncludedSoAWriterCanWithholdIt',
  ),
)
void test(
  'AC-11 AC-9: working files are kept by step in batches, sealed as run inputs are, and none outlives an erased record',
  goProof(
    `${folder}TestAC11WorkingFilesAreSortedByStepInBatchesAndBigOutputsSealedWhenTheStoreSeals`,
    `${folder}TestAC12AC9TheIndexSaysWhatIsOpenAndNoMoreThanTheRecordHolds`,
    `${folder}TestAC9AWorkingFileTheErasedRecordNoLongerGivesIsRemoved`,
  ),
)
void test(
  'AC-37: a run id or a name that would leave the run folder is refused and nothing outside runs/ changes',
  goProof(
    `${folder}TestAC37ARunIDOrStepNameWithSeparatorsOrDotsIsRefusedAndNothingOutsideRunsChanges`,
    `${folder}TestAC37ALinkPlantedInARunFolderLeadsNowhereOutsideIt`,
  ),
)
void test(
  'AC-8: subject:erase reaches run folders and index lines beside records, memory and knowledge (acceptance 10)',
  goProof(
    'internal/subjects/TestAC8EraseReachesRunFoldersAndIndexLinesBesideRecordsMemoryAndKnowledge',
    `${folder}TestAC8AFolderThatCannotBeErasedSaysSo`,
  ),
)
void test(
  'AC-30: an erasure during a live run lists its parts as pending and finishes them once the run ends',
  goProof(
    'internal/subjects/TestAC30EraseDuringALiveRunHoldsItsPartsAndFinishesThemWhenItEnds',
    `${folder}TestAC30APendingErasureFinishesOnlyOnceTheRunEndsAndOnlyOnce`,
    `${folder}TestAC30OnlyARunStillGoingIsLive`,
  ),
)
void test(
  'AC-31: a failed or parked run keeps its working files until 14 days after it is resolved',
  goProof(
    'internal/runfolder/retention/TestAC31AFailedOrParkedRunKeepsItsFilesUntilResolvedPlusThePeriod',
  ),
)
