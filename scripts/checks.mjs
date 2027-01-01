#!/usr/bin/env node
// Runs Baori's checks in stages (scripts/checks/stages.mjs), the same way on a laptop, in the pre-push hook, in Paqad's
// checks stage and in CI. Each stage starts when the one before it is green; inside a stage the checks run side by
// side (BAORI_CHECKS_JOBS at once, 3 by default) and the first failure stops the others. Only the checks the change
// needs run (scripts/checks/scope.mjs, against --base, origin/main by default); --all runs every check. On a clean
// tree a green check leaves a stamp under .git, so the same tree is not checked twice on this laptop; CI never reads
// one, and a part of a check (BAORI_SHARD, BAORI_PLATFORM) neither reads nor leaves one. BAORI_CHECKS_STAGES names another stages module, for the runner's own tests. Flags: --stage <name> or
// --only <name> to run part, --plan to print what would run as JSON, and --github-output to give CI one
// name=true|false line per check (dashes as underscores) for its job conditions.
import { spawn, spawnSync } from 'node:child_process'
import { existsSync, mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import process from 'node:process'

import { ALL_AREAS, areasOf, changedFiles } from './checks/scope.mjs'

const root = join(import.meta.dirname, '..')
const { STAGES } = await import(process.env.BAORI_CHECKS_STAGES ?? './checks/stages.mjs')
const onCi = process.env.CI === 'true'
const inPart = [process.env.BAORI_SHARD, process.env.BAORI_PLATFORM].some(Boolean)
const flag = (name) => {
  const at = process.argv.indexOf(name)
  return at === -1 ? undefined : process.argv[at + 1]
}
const git = (...args) => spawnSync('git', args, { cwd: root, encoding: 'utf8' })

const HAVE = {
  runsc: () =>
    spawnSync('docker', ['info', '--format', '{{json .Runtimes}}'], {
      encoding: 'utf8',
    }).stdout?.includes('runsc') === true,
  macos: () => process.platform === 'darwin',
  docker: () => spawnSync('docker', ['info'], { stdio: 'ignore' }).status === 0,
  'golangci-lint': () =>
    spawnSync('golangci-lint', ['--version'], { stdio: 'ignore' }).status === 0,
}

/** The areas to check: every one with --all, else the change's, else every one when git cannot say. */
function areas() {
  if (process.argv.includes('--all')) return new Set(ALL_AREAS)
  const files = changedFiles(flag('--base') ?? 'origin/main', root)
  return files === undefined ? new Set(ALL_AREAS) : areasOf(files)
}

/** The stages and checks to run, each check marked with why it is skipped when it is. */
export function plan(wanted = areas()) {
  const stage = flag('--stage')
  const only = flag('--only')
  return STAGES.filter((one) => stage === undefined || one.name === stage)
    .map((one) => ({
      name: one.name,
      checks: one.checks
        .filter((check) => only === undefined || check.name === only)
        .map((check) => ({ ...check, skip: skipOf(check, wanted) })),
    }))
    .filter((one) => one.checks.length > 0)
}

function skipOf(check, wanted) {
  if (!wanted.has(check.area)) return `the change does not touch ${check.area}`
  if (check.needs !== undefined && !onCi && !HAVE[check.needs]())
    return `${check.needs} is not available here`
  return undefined
}

const cleanTree = () => {
  const status = git('status', '--porcelain')
  return status.status === 0 && status.stdout.trim() === ''
    ? git('rev-parse', 'HEAD^{tree}').stdout.trim()
    : undefined
}
const stampOf = (tree, name) =>
  join(git('rev-parse', '--git-dir').stdout.trim(), 'baori-checks', tree, name)

/**
 * Runs one check. It starts without the GIT_ variables a git hook exports: a check whose tests run git in a scratch
 * folder would otherwise reach this repository (in a worktree, git init there marks the shared config bare).
 */
function runOne(check, running) {
  return new Promise((resolve) => {
    const env = Object.fromEntries(
      Object.entries({ ...process.env, ...check.env }).filter(([key]) => !key.startsWith('GIT_')),
    )
    const child = spawn(check.run, {
      cwd: root,
      shell: true,
      detached: true,
      stdio: 'inherit',
      env,
    })
    running.add(child)
    child.on('close', (code) => {
      running.delete(child)
      resolve(code === 0)
    })
  })
}

/** Leaves the stamp of a green check on a clean tree, on a laptop only. */
function stamp(tree, name) {
  if (tree === undefined || onCi) return
  const file = join(root, stampOf(tree, name))
  mkdirSync(join(file, '..'), { recursive: true })
  writeFileSync(file, '')
}

/** Why a check is not run: its plan's reason, or a stamp from a green run on this same tree. */
function skipped(check, tree) {
  if (check.skip !== undefined) return check.skip
  const green = tree !== undefined && existsSync(join(root, stampOf(tree, check.name)))
  return green ? 'green on this tree already' : undefined
}

/** The checks to run as tasks: each check alone, except those sharing a serial key, which run one after another. */
function tasksOf(checks) {
  const tasks = new Map()
  for (const check of checks) {
    const key = check.serial ?? check.name
    tasks.set(key, [...(tasks.get(key) ?? []), check])
  }
  return [...tasks.values()]
}

async function runStage(stage, tree) {
  const queue = tasksOf(
    stage.checks.filter((check) => {
      const why = skipped(check, tree)
      if (why !== undefined) process.stdout.write(`[checks] ${check.name}: skipped, ${why}\n`)
      return why === undefined
    }),
  )
  const running = new Set()
  let failed
  const stopAll = (name) => {
    failed ??= name
    for (const child of running) process.kill(-(child.pid ?? 0), 'SIGTERM')
  }
  const worker = async () => {
    for (let task = queue.shift(); task !== undefined; task = queue.shift())
      for (const check of task) {
        if (failed !== undefined) return
        process.stdout.write(`[checks] ${stage.name} / ${check.name}: ${check.run}\n`)
        if (await runOne(check, running)) stamp(tree, check.name)
        else stopAll(check.name)
      }
  }
  await Promise.all(Array.from({ length: Number(process.env.BAORI_CHECKS_JOBS ?? 3) }, worker))
  return failed
}

async function main() {
  const stages = plan()
  if (process.argv.includes('--github-output')) {
    const lines = stages.flatMap((one) =>
      one.checks.map(
        (check) => `${check.name.replaceAll('-', '_')}=${String(check.skip === undefined)}`,
      ),
    )
    writeFileSync(process.env.GITHUB_OUTPUT ?? '/dev/stdout', `${lines.join('\n')}\n`, {
      flag: 'a',
    })
    return 0
  }
  if (process.argv.includes('--plan')) {
    process.stdout.write(`${JSON.stringify(stages, null, 2)}\n`)
    return 0
  }
  const tree = inPart ? undefined : cleanTree()
  for (const stage of stages) {
    const failed = await runStage(stage, tree)
    if (failed !== undefined) {
      process.stderr.write(
        `[checks] ${stage.name} / ${failed} failed, so the later stages did not run.\n`,
      )
      return 1
    }
  }
  process.stdout.write('[checks] every check that this change needs passed.\n')
  return 0
}

if (import.meta.url === `file://${process.argv[1]}`) process.exitCode = await main()
