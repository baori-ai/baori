// @obligation AC-03
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const engine = (name: string): string => `internal/engine/${name}`
const admitted = (name: string): string => `internal/engine/admitted/${name}`

void test(
  'AC-03: Settle runs before the run snapshot and a running run keeps its settings',
  goProof(engine('TestAC03SettleRunsBeforeTheSnapshotAndARunningRunKeepsItsSettings')),
)

void test(
  'AC-03: a Settle error refuses the run',
  goProof(engine('TestAC03ASettleErrorRefusesTheRun')),
)

void test(
  'AC-03: AdmitPlan sees the settled plan and its error refuses the start',
  goProof(engine('TestAC03AdmitPlanSeesTheSettledPlanAndItsErrorRefusesTheStart')),
)

void test(
  'AC-03: with Settle and AdmitPlan unset the engine records the plan it is given',
  goProof(engine('TestAC03UnsetSeamsChangeNothing')),
)

void test(
  'AC-03: AdmitPlan is asked after Admit with the plan of the run',
  goProof(admitted('TestAC03AdmitPlanIsAskedAfterAdmitWithThePlanOfTheRun')),
)

void test(
  'AC-03: an AdmitPlan error refuses the run',
  goProof(admitted('TestAC03AnAdmitPlanErrorRefusesTheRun')),
)

void test(
  'AC-03: an unset AdmitPlan admits every run',
  goProof(admitted('TestAC03AnUnsetAdmitPlanAdmitsEveryRun')),
)
