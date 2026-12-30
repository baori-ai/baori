/**
 * The gate receipt of a release: the local gate's result, the fingerprint of every frozen case and the attack
 * fixtures its frozen case tests ran. Only names, versions and digests; never a case's contents.
 */
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import { readCaseTest, type Release } from '@baori/contract'

import { releaseGateFailed } from '../seams/errors.js'
import type { GateCount, GateResult } from '../seams/release.js'
import { casePathsOf, type FrozenRecord } from '../seams/case.js'
import { releaseEvalsBlocked, releaseInputBroken } from './release-errors.js'

type Gate = Release['gate']
type Fixture = Gate['attack_fixtures'][number]

const total = (count: GateCount): number => count.passed + count.failed

/** Refuses a gate with any failure: a release is written only after a passing gate. */
export function checkGate(result: GateResult): void {
  const failed = result.checks.failed + result.case_tests.failed + result.attack_fixtures.failed
  if (failed > 0) throw releaseGateFailed(result)
  const blocked = (result.evals ?? []).filter(({ state }) => state === 'blocked')
  if (blocked.length > 0) throw releaseEvalsBlocked(blocked.flatMap(({ lines }) => lines))
}

/** The evals of the receipt: inconclusive while an agent has no measured score, so nobody reads it as proven. */
const evalCheckOf = ({ evals = [] }: GateResult): Gate['checks'] => {
  if (evals.length === 0) return []
  const measured = evals.every(({ state }) => state === 'passed')
  const verdict = measured ? 'pass' : 'inconclusive'
  return [{ name: 'evals', verdict, strength: 'deterministic' }]
}

const checksOf = (result: GateResult): Gate['checks'] => [
  ...(
    [
      ['checks', result.checks],
      ['case-tests', result.case_tests],
      ['attack-fixtures', result.attack_fixtures],
    ] as const
  )
    .filter(([, count]) => total(count) > 0)
    .map(([name]) => ({ name, verdict: 'pass', strength: 'deterministic' }) as const),
  ...evalCheckOf(result),
]

const caseTestOf = (root: string, path: string): unknown => {
  try {
    return JSON.parse(readFileSync(join(root, path), 'utf8'))
  } catch {
    throw releaseInputBroken(
      path,
      'the frozen case test is missing or not JSON; run baori test --freeze',
    )
  }
}

const fixturesOf = (root: string, id: string): readonly Fixture[] => {
  const path = casePathsOf(id).caseTest
  const read = readCaseTest(caseTestOf(root, path))
  if (!read.ok) throw releaseInputBroken(path, 'it does not match the case test schema')
  return read.value.attack_fixtures
}

const keyOf = (fixture: Fixture): string => `${fixture.library}\0${fixture.id}\0${fixture.version}`

/** The gate part of the release from the gate's result and the frozen cases of the project. */
export function gateReceiptOf(root: string, result: GateResult, frozen: FrozenRecord): Gate {
  const cases = Object.entries(frozen.cases).sort(([a], [b]) => a.localeCompare(b))
  const ids = cases.map(([id]) => id)
  const fixtures = new Map(
    ids.flatMap((id) => fixturesOf(root, id)).map((fixture) => [keyOf(fixture), fixture]),
  )
  return {
    result: 'pass',
    self_reported: true,
    checks: checksOf(result),
    case_tests: cases.map(([id, frozenCase]) => ({ case_id: id, digest: frozenCase.fingerprint })),
    attack_fixtures: [...fixtures.keys()].sort().flatMap((key) => fixtures.get(key) ?? []),
  }
}
