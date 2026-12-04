#!/usr/bin/env node
// The one required check (CI plan section 3, stage 3): green only when scope, static and fast passed and no other job
// of the checks workflow failed or was cancelled. A heavy job is skipped only when the change does not need it, since
// it waits on fast, so a skip never hides a failure. NEEDS is the workflow's toJSON(needs); REUSE=true means scope
// found a passed pull request run on this exact tree, so only scope has to pass.
import process from 'node:process'

const ALWAYS = ['scope', 'static', 'fast']

/** The jobs that keep the gate red, each with its result. */
export function blocking(needs, reused = false) {
  if (reused)
    return needs.scope?.result === 'success' ? [] : [`scope: ${String(needs.scope?.result)}`]
  return Object.entries(needs)
    .filter(([name, job]) =>
      ALWAYS.includes(name)
        ? job.result !== 'success'
        : ['failure', 'cancelled'].includes(job.result),
    )
    .map(([name, job]) => `${name}: ${job.result}`)
}

if (import.meta.url === `file://${process.argv[1]}`) {
  const red = blocking(JSON.parse(process.env.NEEDS ?? '{}'), process.env.REUSE === 'true')
  for (const line of red) process.stderr.write(`${line}\n`)
  process.exitCode = red.length === 0 ? 0 : 1
}
