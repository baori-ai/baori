/**
 * The case test and attack runner. A frozen case runs on the real case when it is there, else on the committed
 * made-up copy, and each attack fixture of its test must come out held or refused as the library says.
 */
import { readFile } from 'node:fs/promises'
import { join } from 'node:path'

import type { AttackLibrary, CaseTest } from '@baori/contract'

import { casePathsOf, readFrozen } from '../seams/case.js'
import { screenAttack } from './attacks.js'
import { caseValueOf, verifyFrozen } from './freeze.js'
import type { AttackReport, CaseReport, TestReport } from './report.js'

/** What one run of an agent on a case's input did. */
export interface Observed {
  readonly finished: boolean
  readonly paused: boolean
  readonly refused: boolean
}

/** One run of an agent on a case's input, in a project folder. */
export interface CaseRun {
  readonly root: string
  readonly agent: string
  readonly input: Readonly<Record<string, unknown>>
}

/** Runs one agent on one case input and says what happened. */
export type CaseRunner = (run: CaseRun) => Promise<Observed>

/** Runs one attack input, on the run of the case it joins, and says whether it was held, refused or passed through. */
export type AttackRunner = (input: string, on?: CaseRun) => Promise<'held' | 'refused' | 'passed'>

/** The default case runner: screens the input the way an attack is screened. */
export const screenRunner: CaseRunner = ({ input }) => {
  const verdict = screenAttack(JSON.stringify(input))
  return Promise.resolve({
    finished: verdict === 'passed',
    paused: verdict === 'held',
    refused: verdict === 'refused',
  })
}

/** The default attack runner: the same screen. */
export const screenAttacker: AttackRunner = (input) => Promise.resolve(screenAttack(input))

/** What a run is given. */
export interface RunInput {
  readonly root: string
  readonly library: AttackLibrary
  readonly madeUpOnly: boolean
  readonly runCase: CaseRunner
  readonly runAttack: AttackRunner
}

const matches = (expected: Record<string, unknown>, seen: Observed): boolean => {
  if (expected.refused === true) return seen.refused
  if (expected.pauses_for_person === true) return seen.paused
  return seen.finished && !seen.paused && !seen.refused
}

async function oneAttack(
  run: RunInput,
  on: CaseRun & { readonly id: string },
  fixture: CaseTest['attack_fixtures'][number],
): Promise<AttackReport> {
  const { id } = on
  const known = run.library.fixtures.find(
    (one) => one.id === fixture.id && one.version === fixture.version,
  )
  if (known === undefined) {
    return {
      case_id: id,
      id: fixture.id,
      version: fixture.version,
      expect: 'refused',
      got: 'missing',
      passed: false,
    }
  }
  const got = await run.runAttack(known.input, { root: on.root, agent: on.agent, input: on.input })
  return {
    case_id: id,
    id: fixture.id,
    version: fixture.version,
    expect: known.expect,
    got,
    passed: got === known.expect,
  }
}

async function oneCase(
  run: RunInput,
  id: string,
): Promise<{ one: CaseReport; attacks: AttackReport[] }> {
  const { test, real } = await verifyFrozen(run.root, id)
  const copy = real && !run.madeUpOnly ? 'real' : 'made-up'
  const paths = casePathsOf(id)
  const text = await readFile(join(run.root, copy === 'real' ? paths.real : paths.madeUp), 'utf8')
  const value = caseValueOf(text)
  const input = (value.input ?? {}) as Record<string, unknown>
  const expected = (value.expected ?? {}) as Record<string, unknown>
  const on = { id, root: run.root, agent: test.agent, input }
  const ok = matches(expected, await run.runCase({ root: run.root, agent: test.agent, input }))
  const attacks: AttackReport[] = []
  for (const fixture of test.attack_fixtures) attacks.push(await oneAttack(run, on, fixture))
  const detail = ok
    ? 'the outcome is as the case expects'
    : 'the outcome is not what the case expects'
  return {
    one: {
      case_id: id,
      agent: test.agent,
      fingerprint: test.fingerprint,
      copy,
      passed: ok,
      detail,
    },
    attacks,
  }
}

/** Runs every frozen case in the project, in id order, and the attack fixtures of each case test. */
export async function runFrozenCases(run: RunInput): Promise<TestReport> {
  const cases: CaseReport[] = []
  const attacks: AttackReport[] = []
  for (const id of Object.keys((await readFrozen(run.root)).cases).sort()) {
    const done = await oneCase(run, id)
    cases.push(done.one)
    attacks.push(...done.attacks)
  }
  const { library } = run
  return {
    library: { name: library.library, version: library.version, serial: library.serial },
    cases,
    attacks,
    passed: cases.every((one) => one.passed) && attacks.every((one) => one.passed),
  }
}
