#!/usr/bin/env node
// Pushes the chain's release branch and opens its pull request. A second dispatch for the same Paqad version
// while the first pull request is open ends green when it holds the same files, and red when it holds others.
// Every git and gh call takes an argument array, never a shell string.
import { spawnSync } from 'node:child_process'
import console from 'node:console'
import process from 'node:process'
import { pathToFileURL } from 'node:url'

import { refuseSignerChange, signerReview } from './signer.mjs'

const SEMVER = /^\d+\.\d+\.\d+$/

/** Runs one command with an argument array and returns { status, stdout, stderr }. */
export function run(command, args) {
  const result = spawnSync(command, args, { encoding: 'utf8' })
  return {
    status: result.status ?? 1,
    stdout: result.stdout ?? '',
    stderr: result.error ? String(result.error.message) : (result.stderr ?? ''),
  }
}

/** The branch the chain uses for one plain semver Paqad version. */
export function branchFor(version) {
  if (!SEMVER.test(version ?? '')) {
    throw new Error(
      `"${version}" is not a plain version such as 1.136.0, so no branch was made and nothing was pushed.`,
    )
  }
  return `paqad-chain/${version}`
}

/** A caller that runs one command and throws a plain-English error naming it when it fails. */
function caller(exec) {
  return (command, args) => {
    const result = exec(command, args)
    if (result.status !== 0) {
      const detail = result.stderr.trim() || result.stdout.trim() || `exit code ${result.status}`
      throw new Error(`"${[command, ...args].join(' ')}" failed: ${detail}`)
    }
    return result
  }
}

/** Every pull request that has the branch as its head, any state. */
function listPulls(call, branch) {
  const args = ['pr', 'list', '--head', branch, '--state', 'all', '--json', 'number,url,state']
  const listed = call('gh', [...args, '--limit', '20'])
  try {
    return JSON.parse(listed.stdout || '[]')
  } catch {
    throw new Error(`"gh pr list" gave an answer that could not be read: ${listed.stdout.trim()}`)
  }
}

/** Ends green only when the open pull request holds the very tree this run committed. */
function checkOpen(call, branch, open) {
  call('git', ['fetch', 'origin', branch])
  const theirs = call('git', ['rev-parse', 'FETCH_HEAD^{tree}']).stdout.trim()
  const ours = call('git', ['rev-parse', 'HEAD^{tree}']).stdout.trim()
  if (theirs !== ours) {
    throw new Error(
      `${open.url} is open for ${branch} but holds different files than this run made. Close or merge it, then run again.`,
    )
  }
}

/** Pushes the branch: a plain push when new, force-with-lease only over a branch whose pull request is closed. */
function pushBranch(call, branch, pulls) {
  const remote = call('git', ['ls-remote', '--heads', 'origin', `refs/heads/${branch}`])
  const left = remote.stdout.trim().split(/\s+/)[0] ?? ''
  if (left === '') {
    call('git', ['push', 'origin', branch])
    return
  }
  if (!pulls.some((one) => one.state === 'CLOSED')) {
    throw new Error(
      `${branch} already exists on origin with no closed pull request, so it was left alone.`,
    )
  }
  call('git', ['push', `--force-with-lease=refs/heads/${branch}:${left}`, 'origin', branch])
}

/**
 * The description: the note and the signer part, and above them the sentence of a refused plugin build when there is
 * one. The sentence is inline code, so that a name in it makes no link, mention or closing word.
 */
function describe({ note, refusal, signer }) {
  const first = refusal === '' ? '' : `## Needs a change before merge\n\n\`${refusal}\`\n\n`
  return `${first}${note}\n\n${signer}`
}

/**
 * Opens (or recognises) the release pull request. `exec(command, args)` is the runner.
 * Returns { outcome: 'existing' | 'opened', url }. Throws a plain-English error when it must end red.
 */
export function openPullRequest({ version, next, note, refusal = '', files, exec = run }) {
  const branch = branchFor(version)
  const call = caller(exec)
  const title = `Bundle Paqad ${version}, release ${next}`
  const pulls = listPulls(call, branch)
  const open = pulls.find((one) => one.state === 'OPEN')
  call('git', ['config', 'user.name', 'github-actions[bot]'])
  call('git', ['config', 'user.email', '41898282+github-actions[bot]@users.noreply.github.com'])
  call('git', ['checkout', '-b', branch])
  call('git', ['add', '--', ...files])
  call('git', ['commit', '-m', title])
  refuseSignerChange(call)
  if (open) {
    checkOpen(call, branch, open)
    return { outcome: 'existing', url: open.url }
  }
  const body = describe({ note, refusal, signer: signerReview(call) })
  pushBranch(call, branch, pulls)
  const create = ['pr', 'create', '--title', title, '--body', body]
  const created = call('gh', [...create, '--base', 'main', '--head', branch])
  return { outcome: 'opened', url: created.stdout.trim() }
}

/** Reads the workflow's env and runs. Returns the process exit code. */
export function main(
  env = process.env,
  exec = run,
  log = { log: console.log, error: console.error },
) {
  try {
    const files = (env.FILES ?? '').split(/\s+/).filter((one) => one !== '')
    const { PAQAD_VERSION: version, NEXT: next, NOTE: note, REFUSAL: refusal } = env
    const input = { version, next, note, refusal, files, exec }
    const result = openPullRequest(input)
    log.log(
      `${result.outcome === 'existing' ? 'The pull request is already open and holds the same files' : 'Opened'}: ${result.url}`,
    )
    return 0
  } catch (error) {
    log.error(`::error::${error instanceof Error ? error.message : String(error)}`)
    return 1
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  process.exitCode = main()
}
