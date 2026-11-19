/** One acceptance test of section 11.4 as guard scale found it on one server. */
export interface ScaleCheck {
  readonly acceptance: string
  readonly status: 'pass' | 'fail' | 'skipped'
  readonly reason: string
}

/** What guard scale prints for one agent. */
export interface ScaleReport {
  readonly agent: string
  readonly checks: readonly ScaleCheck[]
  readonly warnings: readonly string[]
}

/** The acceptance tests that cannot run on one server, each with why. They are listed, never run. */
export const deferred: readonly { readonly acceptance: string; readonly reason: string }[] = [
  {
    acceptance: '13',
    reason: 'baori deploy --target aws needs an Egret-created setup in a cloud account',
  },
  {
    acceptance: '19',
    reason: 'memory and knowledge over the Data API need Aurora, which one server does not have',
  },
]

/** Reads guard scale's report, or says what it printed instead. */
export function reportOf(agent: string, printed: string): ScaleReport {
  try {
    const report = JSON.parse(printed) as Partial<ScaleReport> & { readonly agent: string }
    if (Array.isArray(report.checks)) {
      return { agent: report.agent, checks: report.checks, warnings: report.warnings ?? [] }
    }
    return noReport(agent, printed)
  } catch {
    return noReport(agent, printed)
  }
}

/** The report of an agent whose guard scale printed no report: acceptance 4 fails naming what it printed. */
function noReport(agent: string, printed: string): ScaleReport {
  return {
    agent,
    checks: [
      { acceptance: '4', status: 'fail', reason: `guard scale gave no report: ${printed.trim()}` },
    ],
    warnings: [],
  }
}

/** The lines of one agent's report: a line per acceptance test, then each warning. */
export function reportLines(report: ScaleReport): string[] {
  return [
    ...report.checks.map(
      ({ acceptance, status, reason }) =>
        `${report.agent}: acceptance ${acceptance} ${status}: ${reason}`,
    ),
    ...report.warnings.map((warning) => `${report.agent}: warning: ${warning}`),
  ]
}

/** The lines that list the acceptance tests deferred because they need more than one server. */
export function deferredLines(): string[] {
  return deferred.map(
    ({ acceptance, reason }) =>
      `acceptance ${acceptance} skipped, it needs more than one server: ${reason}`,
  )
}

/** Whether any check of any report failed. A warning never fails the scale test. */
export const anyFailed = (reports: readonly ScaleReport[]): boolean =>
  reports.some((report) => report.checks.some((check) => check.status === 'fail'))
