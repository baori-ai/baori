#!/usr/bin/env node
// node scripts/aws-sandbox.mjs setup|teardown|sweep|env: the repeatable AWS sandbox. Each subcommand plans its aws,
// docker, cosign and go calls first; --dry-run prints them and calls nothing, a run without --yes prints them and
// refuses, and a confirmed run first checks the caller's account. Nothing runs at import time.
import { spawnSync } from 'node:child_process'
import { accessSync, constants, existsSync, mkdirSync, readFileSync } from 'node:fs'
import { delimiter, join, resolve } from 'node:path'
import process from 'node:process'
import { pathToFileURL } from 'node:url'

import {
  defaultVpc,
  discoverSetup,
  discoverSweep,
  discoverTeardown,
} from './aws-sandbox/discover.mjs'
import { call, describe, execute } from './aws-sandbox/execute.mjs'
import { inputsOf } from './aws-sandbox/inputs.mjs'
import { kindsFor } from './aws-sandbox/kinds.mjs'
import { closing, planSetup } from './aws-sandbox/setup.mjs'
import { keyFiles } from './aws-sandbox/setup-image.mjs'
import { planSweep } from './aws-sandbox/sweep.mjs'
import { LEFT, planTeardown } from './aws-sandbox/teardown.mjs'

const TOOLS = ['aws', 'docker', 'cosign', 'go']

/** The runner seam: an argument array to execFile-style spawnSync, never a shell string. */
export const spawnRunner =
  (root) =>
  (argv, options = {}) => {
    const result = spawnSync(argv[0], argv.slice(1), {
      cwd: join(root, options.cwd ?? '.'),
      encoding: 'utf8',
      input: options.input,
      stdio: options.interactive === true ? 'inherit' : 'pipe',
    })
    if (result.error !== undefined)
      return { status: 127, stdout: '', stderr: `${argv[0]}: ${result.error.message}` }
    return { status: result.status ?? 1, stdout: result.stdout ?? '', stderr: result.stderr ?? '' }
  }

/** Whether a tool is on PATH, read from the folders without running anything. */
export const onPath = (tool, path = process.env.PATH ?? '') =>
  path.split(delimiter).some((folder) => {
    try {
      accessSync(join(folder, tool), constants.X_OK)
      return true
    } catch {
      return false
    }
  })

/** The plan a dry run or an unconfirmed run prints: nothing is read, so setup assumes nothing is there yet. */
const shownPlan = (inputs) => {
  if (inputs.command === 'setup') return planSetup(inputs)
  if (inputs.command === 'teardown')
    return planTeardown(inputs, { ownsProvider: inputs.githubRepo !== undefined })
  const read = [
    'resourcegroupstaggingapi get-resources',
    'lambda get-function',
    'logs describe-log-groups',
  ]
  return [
    { resource: `then, per finished environment, ${read.join(', ')}`, kind: 'sweep-discovery' },
  ]
}

/** The first call of a confirmed run: the caller's account must be the one --account names. */
const checkAccount = (inputs, runner) => {
  const identity = JSON.parse(
    call(runner, ['aws', 'sts', 'get-caller-identity', '--output', 'json']),
  )
  if (identity.Account !== inputs.account) {
    throw new Error(
      `the caller is in account ${String(identity.Account)}, not --account ${inputs.account}: refusing`,
    )
  }
}

const setup = (inputs, deps) => {
  const missing = TOOLS.filter((tool) => !deps.onPath(tool))
  if (missing.length > 0) throw new Error(`setup needs ${missing.join(', ')} on PATH`)
  mkdirSync(inputs.keyDir, { recursive: true, mode: 0o700 })
  const privateKey = keyFiles(inputs).privateKey
  const state = discoverSetup(inputs, {
    runner: deps.runner,
    fileExists: deps.fileExists,
    privateKey,
  })
  if (!state.exists.has('cluster') && !defaultVpc(inputs, deps.runner)) {
    throw new Error(`${inputs.region} has no default VPC, which the Aurora cluster needs`)
  }
  return { steps: planSetup(inputs, state), after: closing(inputs) }
}

const confirmedPlan = (inputs, deps) => {
  if (inputs.command === 'setup') return setup(inputs, deps)
  if (inputs.command === 'teardown') {
    return { steps: planTeardown(inputs, discoverTeardown(inputs, deps.runner)), after: LEFT }
  }
  const seen = discoverSweep(inputs, { runner: deps.runner, now: deps.now() })
  return { steps: planSweep(inputs, seen), after: 'Sweep done.' }
}

/** env prints the exports of the env file setup wrote. */
const printEnv = (inputs, deps) => {
  if (!existsSync(inputs.envFile)) throw new Error(`${inputs.envFile} is missing: run setup first`)
  const lines = readFileSync(inputs.envFile, 'utf8')
    .split('\n')
    .filter((line) => line.includes('='))
  deps.out(lines.map((line) => `export ${line}`).join('\n'))
  return 0
}

/** Runs one subcommand and gives its exit code. */
export const main = (args, deps) => {
  const inputs = inputsOf(args, deps.root, deps.home)
  if (inputs.command === 'env') return printEnv(inputs, deps)
  if (inputs.dryRun || !inputs.yes) {
    for (const step of shownPlan(inputs)) deps.out(describe(step))
    if (inputs.dryRun) return 0
    deps.err(
      `aws-sandbox ${inputs.command}: refusing to run for real without --yes; the plan is above`,
    )
    return 1
  }
  checkAccount(inputs, deps.runner)
  const { steps, after } = confirmedPlan(inputs, deps)
  execute(steps, {
    runner: deps.runner,
    kinds: kindsFor(inputs),
    log: deps.out,
    ...(deps.sleep === undefined ? {} : { now: deps.now, sleep: deps.sleep }),
  })
  deps.out(after)
  return 0
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  const root = resolve(import.meta.dirname, '..')
  try {
    process.exitCode = main(process.argv.slice(2), {
      root,
      runner: spawnRunner(root),
      onPath: (tool) => onPath(tool),
      fileExists: existsSync,
      now: () => Date.now(),
      out: (line) => process.stdout.write(`${line}\n`),
      err: (line) => process.stderr.write(`${line}\n`),
    })
  } catch (error) {
    process.stderr.write(`aws-sandbox: ${error.message}\n`)
    process.exitCode = 1
  }
}
