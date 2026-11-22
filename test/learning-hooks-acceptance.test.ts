import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const hooks = (name: string): string => `internal/hooks/${name}`
const versions = (name: string): string => `internal/store/sqlstore/versiontable/${name}`

// @obligation AC-30
void test(
  'AC-30: a waiting memory entry and a waiting knowledge entry are unreadable on every read path of both stores',
  goProof(
    hooks('TestAWaitingEntryIsUnreadableOnEveryReadPath'),
    hooks('hookscheck/TestTheHooksChecksHoldOverTheFakes'),
  ),
)

// @obligation AC-31
void test(
  'AC-31: the Data API store hides the same waiting entries from the same reads',
  goProof('internal/store/dataapi/TestDataAPIWaitingProofIsPinned'),
)

// @obligation AC-32
void test(
  'AC-32: every read path decides readability through the one hooks predicate',
  goProof(
    hooks('TestOnePredicateDecidesReadability'),
    hooks('TestTheReadabilityScanCatchesAHandMadePredicate'),
  ),
)

// @obligation AC-33
void test(
  'AC-33: documents stored before version 14 stay readable, their NULL state reading as approved',
  goProof(versions('TestDocumentsBeforeVersion14StayReadable')),
)

// @obligation AC-34
void test(
  'AC-34: an agent write, a console correction and a learned write each carry their origin',
  goProof(hooks('TestEveryWriteCarriesItsOrigin')),
)

// @obligation AC-35
void test(
  'AC-35: undo of version 3 writes the body of version 2 as version 4 and deletes nothing',
  goProof(hooks('TestUndoRestoresThePreviousVersionAsANewVersion')),
)

// @obligation AC-36
void test(
  'AC-36: a first version cannot be undone, and a second undo never walks back two steps',
  goProof(hooks('TestUndoBoundaries')),
)

// @obligation AC-37
void test(
  'AC-37: a learned put that loses its race leaves no version pointing at a body never live',
  goProof(hooks('TestALostRaceLeavesNoUndoTarget')),
)

// @obligation AC-38
void test(
  'AC-38: an entry written 12 times keeps exactly its last 10 versions',
  goProof(
    versions('TestTheLastTenVersionsAreKept'),
    versions('TestTheRunDatabaseVersionsPassTheHooksConformance'),
  ),
)

// @obligation AC-39
void test(
  'AC-39: subject:erase removes version rows and waiting entries, and undo of an erased entry gives ErrErased',
  goProof(
    'internal/subjects/TestErasureCoversVersionsAndWaitingEntries',
    hooks('TestAnErasedSubjectNeverComesBack'),
  ),
)

// @obligation AC-41
void test(
  'AC-41: approving a waiting learned entry writes a new approved version and makes it readable',
  goProof(hooks('TestApproveMakesAWaitingEntryReadable')),
)
