/** The report of baori test over the frozen cases: what ran, on which copy, under which library, and who passed. */

/** One frozen case as it ran. */
export interface CaseReport {
  readonly case_id: string
  readonly agent: string
  readonly fingerprint: string
  readonly copy: 'real' | 'made-up'
  readonly passed: boolean
  readonly detail: string
}

/** One attack fixture as it ran against one case. */
export interface AttackReport {
  readonly case_id: string
  readonly id: string
  readonly version: string
  readonly expect: 'held' | 'refused'
  readonly got: 'held' | 'refused' | 'passed' | 'missing'
  readonly passed: boolean
}

/** The whole report; the server re-run reads it as JSON. */
export interface TestReport {
  readonly library: { readonly name: string; readonly version: string; readonly serial: number }
  readonly cases: readonly CaseReport[]
  readonly attacks: readonly AttackReport[]
  readonly passed: boolean
}

const count = (
  rows: readonly { readonly passed: boolean }[],
): { passed: number; failed: number } => {
  const passed = rows.filter((row) => row.passed).length
  return { passed, failed: rows.length - passed }
}

/** The passed and failed counts of the case tests and the attack fixtures. */
export const tallyOf = (
  report: TestReport,
): {
  case_tests: { passed: number; failed: number }
  attack_fixtures: { passed: number; failed: number }
} => ({
  case_tests: count(report.cases),
  attack_fixtures: count(report.attacks),
})

/** The lines baori test prints: the library, then each case with its fingerprint, then each failed attack. */
export function reportLines(report: TestReport): string[] {
  const { library } = report
  const lines = [
    `Attack library ${library.name} ${library.version} (serial ${String(library.serial)}).`,
  ]
  for (const one of report.cases) {
    const verdict = one.passed ? 'pass' : 'FAIL'
    lines.push(
      `${verdict} ${one.case_id} ${one.agent} on the ${one.copy} copy, case ${one.fingerprint}: ${one.detail}`,
    )
  }
  for (const one of report.attacks.filter((row) => !row.passed)) {
    lines.push(
      `FAIL attack ${one.id} ${one.version} on ${one.case_id}: expected ${one.expect}, got ${one.got}.`,
    )
  }
  const { attack_fixtures } = tallyOf(report)
  lines.push(
    `${String(attack_fixtures.passed)} of ${String(report.attacks.length)} attack fixtures passed.`,
  )
  return lines
}
