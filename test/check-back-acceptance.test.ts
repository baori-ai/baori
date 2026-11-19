import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const engine = 'internal/engine/'
const check = 'internal/engine/checkback/'

void test(
  'AC-28: a reminder that finds nothing arms exactly one next, and a second firing resumes nothing',
  goProof(
    `${engine}TestAC28AC33AReminderThatFindsNothingArmsExactlyOneNextAndTheRunShowsWaiting`,
    `${check}TestAC26AC28AFiredReminderAnswersAReadyJobAndArmsOneNextForOneNotReady`,
  ),
)
void test(
  'AC-30: no reminder is armed at or past the deadline',
  goProof(`${engine}TestAC30NoReminderIsArmedAtOrPastTheDeadline`),
)
void test(
  'AC-31: a ticket and a check-back that both answer resume the step once',
  goProof(`${engine}TestAC31ATicketAndACheckBackThatBothAnswerResumeTheStepOnce`),
)
void test(
  'AC-32: a reminder wake makes one keyed read of its step and never loads the whole run',
  goProof(
    `${engine}TestAC32AReminderWakeMakesOneKeyedReadOfItsStepAndNeverLoadsTheRun`,
    `${check}TestAC32AKeyedReminderArmsOneNextOrAnswersAndToldWhenItsStoreFails`,
    'internal/wakes/TestAC32ACheckBackWakeRunsItsReminderByKeyAndSweepsNothing',
    'internal/store/memory/TestStoreConformanceOnTheMemoryStore/43_B9_AC-32_one_step_is_read_by_its_run_and_path_alone',
    'internal/store/embedded/TestAC1StoreConformanceOnTheEmbeddedStore/43_B9_AC-32_one_step_is_read_by_its_run_and_path_alone',
  ),
)
void test(
  'AC-33: a reminder that finds the job not done leaves the run waiting with its next reminder',
  goProof(`${engine}TestAC28AC33AReminderThatFindsNothingArmsExactlyOneNextAndTheRunShowsWaiting`),
)
void test(
  'AC-34: a parked step keeps its first reminder and the check gets the step ticket',
  goProof(`${check}TestAC34AParkedStepKeepsItsFirstReminderAndItsWakeCarriesItsAttempt`),
)
