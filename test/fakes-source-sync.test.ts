import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const guard = 'cmd/guard/'
const knowledgestep = 'internal/engine/knowledgestep/'
const guardsync = 'internal/guardsync/'

// @obligation AC-21
void test(
  'AC-21: a fakes re-sync of a connection source reads a changed document again and keeps one source per document',
  goProof(`${guard}TestAC21AFakesReSyncReadsAChangedDocumentAgainAndKeepsOneSourcePerDocument`),
)

// @obligation AC-22
void test(
  'AC-22: a fakes re-sync of a connection source removes a document removed from the library',
  goProof(`${guard}TestAC22AFakesReSyncRemovesADocumentRemovedFromTheLibrary`),
)

// @obligation AC-23
void test(
  'AC-23: a fakes sync names Word and PDF files as not read, from a library and from a folder',
  goProof(
    `${guard}TestAC23AFakesSyncOfALibraryNamesItsWordAndPDFFilesAsNotRead`,
    `${knowledgestep}TestAC23AFolderReadInCountsItsWordAndPDFFilesAsNotRead`,
  ),
)

// @obligation AC-26
void test(
  'AC-26: a fakes sync whose source tool is withdrawn fails naming the connection and changes nothing',
  goProof(
    `${guard}TestAC26AFakesSyncWhoseSourceToolIsWithdrawnFailsNamingTheConnectionAndChangesNothing`,
    `${guardsync}TestAFakesSourceCallGivesTheWorkersStatedFailureAsItIs`,
  ),
)

void test(
  'RL-bf60: a fakes sync calls its source tools on the current worker and reaches nothing live',
  goProof(
    `${guard}TestRLbf60AFakesSyncCallsItsSourceToolsOnTheCurrentWorkerAndReachesNothingLive`,
    `${guard}TestAFakesGuardReadsAConnectionSourceThroughTheWorkerAndBuildsNoLiveExecutor`,
  ),
)
