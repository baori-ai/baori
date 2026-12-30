#!/usr/bin/env node
// The one required check (CI plan section 3, stage 3): green only when scope, static and fast passed and every other
// job of the checks workflow passed or was skipped. A heavy job is skipped only when the change does not need it, since
// it waits on fast, so a skip never hides a failure. Any other result blocks: a failure, a cancel, a job GitHub never
// gave a runner ("abandoned") or a result GitHub adds later. The framework and view suites run with no coverage floor of
// their own, so the job that judges it may be skipped only when its suite was. NEEDS is the workflow's toJSON(needs); REUSE=true means
// scope found a passed pull request run on this exact tree, so only scope has to pass.
import process from 'node:process'

const ALWAYS = ['scope', 'static', 'fast']
const JUDGED_BY = { framework: 'framework-coverage', view: 'view-coverage' }

/** The suites that passed while nothing judged their coverage. */
const unjudged = (needs) =>
  Object.entries(JUDGED_BY)
    .filter(
      ([suite, floor]) => needs[suite]?.result === 'success' && needs[floor]?.result === 'skipped',
    )
    .map(([, floor]) => `${floor}: skipped, so no coverage floor was judged`)

/** The jobs that keep the gate red, each with its result. */
export function blocking(needs, reused = false) {
  if (reused)
    return needs.scope?.result === 'success' ? [] : [`scope: ${String(needs.scope?.result)}`]
  const red = Object.entries(needs)
    .filter(([name, job]) =>
      ALWAYS.includes(name)
        ? job.result !== 'success'
        : !['success', 'skipped'].includes(job.result),
    )
    .map(([name, job]) => `${name}: ${job.result}`)
  return [...red, ...unjudged(needs)]
}

if (import.meta.url === `file://${process.argv[1]}`) {
  const red = blocking(JSON.parse(process.env.NEEDS ?? '{}'), process.env.REUSE === 'true')
  for (const line of red) process.stderr.write(`${line}\n`)
  process.exitCode = red.length === 0 ? 0 : 1
}
