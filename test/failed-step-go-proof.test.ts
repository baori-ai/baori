import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

void test(
  'AC-155: a failed step hands its run to the team once, also after a resume',
  goProof('internal/engine/TestAC155AFailedStepHandsItsRunToTheTeamOnceAlsoAfterAResume'),
)

void test(
  'AC-155: a step that stops with a reason puts it in the outcome of the run',
  goProof('internal/engine/TestAC155AStepThatStopsWithAReasonPutsItInTheOutcome'),
)
