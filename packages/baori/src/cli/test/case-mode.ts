import { join } from 'node:path'

import { loadAttacks, readSeenSerial, recordSeenSerial } from '../../case-test/attacks.js'
import { freezeCase } from '../../case-test/freeze.js'
import { reportLines } from '../../case-test/report.js'
import { saveReport } from '../../case-test/saved-report.js'
import { saveStepTests, stepRowsOf } from '../../case-test/step-tests.js'
import { runFrozenCases, type AttackRunner, type CaseRunner } from '../../case-test/run-case.js'
import { readFrozen } from '../../seams/case.js'
import type { Io } from '../io.js'
import type { TestFlags } from './test-flags.js'

/**
 * The boundaries the case test replaces: the clock, the attack library file and the two runners. The runners are
 * required, so every case and attack fixture runs through an agent (the guard on fakes in baori test).
 */
export interface CaseSeams {
  readonly clock?: () => Date
  readonly library?: string
  readonly runCase: CaseRunner
  readonly runAttack: AttackRunner
}

const root = (io: Io): string => io.cwd

/** baori test --freeze <case-id>: writes the case test and the freeze record, and prints the case fingerprint. */
export async function freezeMode(
  id: string,
  io: Io,
  seams: Pick<Partial<CaseSeams>, 'clock' | 'library'>,
): Promise<number> {
  const clock = seams.clock ?? ((): Date => new Date())
  const library = await loadAttacks({
    clock,
    seenSerial: await readSeenSerial(root(io)),
    ...(seams.library === undefined ? {} : { file: seams.library }),
  })
  const fingerprint = await freezeCase({ root: root(io), id, library, clock })
  io.out(`Froze ${id} on case ${fingerprint}, with ${library.library} ${library.version}.`)
  return 0
}

/** baori test: runs every frozen case test and its attack fixtures, and prints or returns the report. */
export async function caseMode(flags: TestFlags, io: Io, seams: CaseSeams): Promise<number> {
  const project = root(io)
  if (Object.keys((await readFrozen(project)).cases).length === 0) {
    io.out(
      `No frozen case tests in ${join(project, 'tests', 'cases')}. Freeze one with baori test --freeze <case-id>.`,
    )
    return 0
  }
  const library = await loadAttacks({
    clock: seams.clock ?? ((): Date => new Date()),
    seenSerial: await readSeenSerial(project),
    ...(seams.library === undefined ? {} : { file: seams.library }),
  })
  const report = await runFrozenCases({
    root: project,
    library,
    madeUpOnly: flags.madeUp,
    runCase: seams.runCase,
    runAttack: seams.runAttack,
  })
  await recordSeenSerial(project, library.serial)
  await saveReport(project, report)
  await saveStepTests(project, await stepRowsOf(project, report))
  for (const line of flags.json ? [JSON.stringify(report)] : reportLines(report)) io.out(line)
  return report.passed ? 0 : 1
}
