// @obligation AC-44
// @obligation AC-45
// @obligation AC-46
// @obligation AC-47
// @obligation AC-48
// @obligation AC-49
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const rotation = (name: string): string => `internal/cryptojob/rotation/${name}`

void test(
  'AC-44: no key at day 89, a new server key at day 90 announced before use, a new memory key at day 365',
  goProof(
    rotation('TestAC44NoKeyAtDay89ANewServerKeyAtDay90AnnouncedBeforeUseAndAMemoryKeyAtDay365'),
  ),
)

void test(
  'AC-44: a clock jump past two periods and two ticks add one key',
  goProof(rotation('TestAC44AClockJumpPastTwoPeriodsAndTwoTicksAddOneKey')),
)

void test(
  'AC-44: old public keys are kept with their dates',
  goProof(rotation('TestAC44OldPublicKeysAreKeptWithTheirDates')),
)

void test(
  'AC-45: after a rotation new data is sealed under the new key and old data still opens',
  goProof(rotation('TestAC45AfterARotationNewDataIsSealedUnderTheNewKeyAndOldDataStillOpens')),
)

void test(
  'AC-46: a sweep stopped after N of M values resumes and re-seals exactly M',
  goProof(rotation('TestAC46ASweepStoppedAfterNOfMValuesResumesAndReSealsExactlyM')),
)

void test(
  'AC-46: the sweep resumes from the cursor saved in a durable store after a restart',
  goProof(rotation('TestAC46TheSweepResumesFromTheCursorSavedInADurableStoreAfterARestart')),
)

void test(
  'AC-46: a customer write during the sweep wins and is not sealed again',
  goProof(rotation('TestAC46ACustomerWriteDuringTheSweepWinsAndIsNotSealedAgain')),
)

void test(
  'AC-47: retiring is refused while any value uses the old key',
  goProof(rotation('TestAC47RetiringIsRefusedWhileAnyValueUsesTheOldKey')),
)

void test(
  'AC-48: erasure and subject show find a subject written under an older memory key',
  goProof(rotation('TestAC48ErasureAndSubjectShowFindASubjectWrittenUnderAnOlderMemoryKey')),
)

void test(
  'AC-48: a found subject is re-keyed in one step and a newer record wins',
  goProof(rotation('TestAC48AFoundSubjectIsReKeyedInOneStepAndANewerRecordWins')),
)

void test(
  'AC-49: rotation and sweep logs hold key ids, algorithms, events and counts only',
  goProof(rotation('TestAC49RotationAndSweepLogsHoldKeyIDsAlgorithmsEventsAndCountsOnly')),
)
