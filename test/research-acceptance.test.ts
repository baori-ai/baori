import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const research = 'internal/engine/research/'
const engine = 'internal/engine/'

void test(
  'AC-23: a research step whose join asks one more round runs a second round, gets every answer and gap, and records research.round for each',
  goProof(
    `${engine}TestAC23AResearchStepRunsASecondRoundWhenTheJoinAsksAndRecordsEachRound`,
    `${research}TestAC23AJoinAskingOneMoreRoundGetsEveryAnswerAndGapAndASecondRoundRuns`,
  ),
)
void test(
  'AC-23: a late or failed branch leaves a named gap, and the rounds cap, the branches cap and a spent budget end the research',
  goProof(
    `${research}TestAC23AFailedBranchLeavesAGapWithItsSentence`,
    `${research}TestAC23TheRoundsCapEndsResearchWithTheAnswerSoFar`,
    `${research}TestAC23TheBranchesCapLeavesNamedGapsAndEndsTheRounds`,
    `${research}TestAC23ASpentBudgetCapsTheRounds`,
    `${engine}TestAC23AFailedSplitFailsTheResearchStepAndAJoinWithNoAnswerFieldIsTheAnswer`,
  ),
)
