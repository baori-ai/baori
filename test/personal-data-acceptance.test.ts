import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// The personal-data permission and the subject correction (rule 15) are proved by Go tests in the runtime; each
// title below runs them, because the acceptance check reads no _test.go file (RL-07da).

// @obligation AC-2
void test(
  'AC-2: a key holding only operator does not hold personal-data and the dev key holds it in fakes mode only',
  goProof('internal/keys/TestPersonalDataIsNotImpliedByOperator'),
)

// @obligation AC-35
void test(
  'AC-35: show, erase and correct need personal-data or the dev key in fakes, refused before any record is read',
  goProof(
    'internal/subjects/TestSubjectsNeedPersonalDataForShowEraseAndCorrect',
    'internal/server/TestTheGuardGivesTheSubjectRoutesToPersonalDataAndTheDevKeyInFakesOnly',
  ),
)

// @obligation AC-36
void test(
  'AC-36: correct replaces a memory record, keeps no old value in the record or its kept versions and gives the same result twice',
  goProof(
    'internal/subjects/TestCorrectReplacesAMemoryRecordAndKeepsNoOldValue',
    'internal/subjects/TestCorrectOfALearnedEntryKeepsNoOlderVersionText',
  ),
)

// @obligation AC-37
void test(
  'AC-37: correct is audited with action, who and when and never a value',
  goProof('internal/subjects/TestCorrectIsAuditedWithoutValues'),
)

// @obligation AC-38
void test(
  'AC-38: correct refuses bad bodies with a sentence and never moves a record to another subject',
  goProof('internal/subjects/TestCorrectRefusesBadBodiesAndNeverMovesARecord'),
)

// @obligation AC-143
void test(
  'AC-143: a marked person corrects a record after a fresh step-up, and every other try changes nothing',
  goProof(
    'internal/server/TestAC143AMarkedPersonCorrectsARecordAfterStepUpAndTheNextRecallGivesTheNewText',
    'internal/server/TestAC143APersonWithoutThePersonalDataMarkCorrectsNothingEvenAsOperator',
    'internal/server/TestAC143AMissingUsedOrOldStepUpCorrectsNothing',
    'internal/server/TestAC143AnEmptyTextAnUnknownRecordAndAChangedRecordAreRefusedAndChangeNothing',
  ),
)
