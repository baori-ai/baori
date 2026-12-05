#!/usr/bin/env node
// Green-tree reuse (CI plan fix 4): on a push to main, a checks run that passed on a pull request whose head has
// exactly this commit's tree already proved these bytes, so the push records reuse=true and runs nothing again. The
// tree is git's content hash of every file; a different tree, a failed lookup or no such run means reuse=false and
// every check runs. It writes reuse=true|false to GITHUB_OUTPUT and names the run it reused.
import { spawnSync } from 'node:child_process'
import { appendFileSync } from 'node:fs'
import process from 'node:process'

/** The passed pull request run whose head commit has this tree, or undefined. */
export function greenTwin(tree, runs, treeOf) {
  return runs.find(
    (run) =>
      run.conclusion === 'success' && run.event === 'pull_request' && treeOf(run.head_sha) === tree,
  )
}

const gh = (path) => {
  const done = spawnSync('gh', ['api', path], { encoding: 'utf8' })
  if (done.status !== 0) throw new Error(`gh api ${path} failed: ${done.stderr}`)
  return JSON.parse(done.stdout)
}

function main() {
  const repo = process.env.GITHUB_REPOSITORY
  const tree = spawnSync('git', ['rev-parse', 'HEAD^{tree}'], { encoding: 'utf8' }).stdout.trim()
  let twin
  try {
    const { workflow_runs: runs } = gh(
      `repos/${repo}/actions/workflows/checks.yml/runs?event=pull_request&status=success&per_page=30`,
    )
    twin = greenTwin(tree, runs, (sha) => gh(`repos/${repo}/git/commits/${sha}`).tree.sha)
  } catch (error) {
    process.stderr.write(`No reuse, every check runs: ${error.message}\n`)
  }
  if (twin !== undefined)
    process.stdout.write(`Reusing ${twin.html_url}, which passed on tree ${tree}.\n`)
  appendFileSync(
    process.env.GITHUB_OUTPUT ?? '/dev/stdout',
    `reuse=${String(twin !== undefined)}\n`,
  )
}

if (import.meta.url === `file://${process.argv[1]}`) main()
