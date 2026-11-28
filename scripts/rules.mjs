#!/usr/bin/env node
import { execFileSync } from 'node:child_process'
import { existsSync, readdirSync, rmSync } from 'node:fs'
import { cpus } from 'node:os'
import { join, relative, resolve } from 'node:path'
import process from 'node:process'

import { loadPaqadDigest, loadRuleScripts } from './find-paqad.mjs'
import { mapProblems } from './rule-map-check.mjs'

const INSTALL_SENTENCE =
  'npm run rules needs paqad-ai and found it neither on PATH nor through ' +
  '.paqad/framework-path.txt. Install it with `npm install -g paqad-ai`, then run this again.'
const MAP = 'docs/instructions/rules/rule-script-map.yml'
const CALLED = ['isRuleScriptMapStale', 'loadRuleScriptMap', 'runFixtures', 'runRuleScriptsAsync']
const SCRIPTS = '.paqad/scripts/rules'
const TIMEOUT_ENV = 'BAORI_RULES_SCRIPT_TIMEOUT_MS'
const DEFAULT_TIMEOUT_MS = 120_000
const LEFT_OUT = /^\.paqad\/scripts\/rules\/(.*\/)?__fixtures__\/|\.woff2$/
const NOT_SCRIPTS = new Set(['__fixtures__', '.cache', '.history'])

const trackedFiles = (root) =>
  execFileSync('git', ['ls-files', '-z'], { cwd: root, encoding: 'utf8', maxBuffer: 2 ** 28 })
    .split('\0')
    .filter((file) => file !== '' && !LEFT_OUT.test(file) && existsSync(join(root, file)))

const asGlob = (file) => file.replace(/[$^*+?()[\]!{}|@\\]/g, '\\$&')

const scriptsOnDisk = (root, dir = SCRIPTS) => {
  if (!existsSync(join(root, dir))) return []
  return readdirSync(join(root, dir), { withFileTypes: true }).flatMap((entry) => {
    const path = `${dir}/${entry.name}`
    if (entry.isDirectory()) return NOT_SCRIPTS.has(entry.name) ? [] : scriptsOnDisk(root, path)
    return entry.name.endsWith('.mjs') ? [path] : []
  })
}

const sweepProblems = (result) => {
  if (result.skipped !== undefined) return [`${result.script}: did not run: ${result.skipped}`]
  if (result.warning === undefined) return []
  if (result.warning.startsWith('script exited')) return [`${result.script}: ${result.warning}`]
  return [`${result.script}: wrote to stderr: ${result.warning}`]
}

const fixtureProblems = (script, outcome) => {
  if (outcome.missing_fixtures || outcome.pass_fixtures === 0 || outcome.fail_fixtures === 0) {
    return [`${script}: needs both pass and fail fixtures`]
  }
  if (outcome.missing_binaries?.length > 0) {
    return [
      `${script}: missing ${outcome.missing_binaries.join(', ')}, so its fixtures did not run`,
    ]
  }
  return outcome.failures.map(({ fixture, expected, actual, detail }) => {
    const why = detail ?? `expected ${expected}, got ${String(actual)}`
    return `${script}: fixture ${fixture}: ${why}`
  })
}

const report = (title, lines) => {
  if (lines.length === 0) return
  process.stdout.write(`${title}\n${lines.map((line) => `  ${line}`).join('\n')}\n`)
}

const findingLines = (results) =>
  results.flatMap((result) =>
    result.findings.map(({ file, line, message }) => {
      const where = line === undefined ? file : `${file}:${String(line)}`
      return `${where} ${result.rule_id} ${message} (${relative(SCRIPTS, result.script)})`
    }),
  )

const scriptLines = (paqad, root, { registered, results }) => [
  ...results.flatMap(sweepProblems),
  ...scriptsOnDisk(root)
    .filter((path) => !registered.includes(path))
    .map((path) => `${path}: on disk but not registered in ${MAP}`),
  ...registered
    .filter((path) => existsSync(join(root, path)))
    .flatMap((path) => fixtureProblems(path, paqad.runFixtures(join(root, path)))),
]

const nothingToCheck = (root, files, registered) => {
  if (files.length === 0) {
    return `npm run rules found no tracked files in ${root}, so it checked nothing. Add the files with git add, then run this again.`
  }
  if (registered.length === 0) {
    return `${MAP} registers no scripts, so npm run rules checked nothing. Run paqad-ai rules compile and register the scripts.`
  }
  return null
}

const scriptTimeoutMs = (env = process.env) => {
  const raw = env[TIMEOUT_ENV]
  if (raw === undefined || raw === '') return DEFAULT_TIMEOUT_MS
  const value = Number(raw)
  if (!Number.isInteger(value) || value < 1) {
    throw new Error(
      `${TIMEOUT_ENV} is ${JSON.stringify(raw)}, which is not a whole number of milliseconds. Set it to a positive whole number or unset it.`,
    )
  }
  return value
}
// Few scripts at once, so a loaded machine does not push one past its limit.
const defaultConcurrency = () => Math.max(1, Math.min(4, cpus().length >> 1))

const freshRun = async (paqad, root, options) => {
  const run = (opts) => paqad.runRuleScriptsAsync({ ...opts, concurrency: defaultConcurrency() })
  const first = await run(options)
  if (first.from_cache === true) rmSync(join(root, SCRIPTS, '.cache/report.json'), { force: true })
  return first.from_cache === true ? run(options) : first
}

const missingCalls = (paqad) => {
  const gone = CALLED.filter((name) => typeof paqad[name] !== 'function')
  if (gone.length === 0) return null
  return `npm run rules needs ${gone.join(', ')} from paqad-ai/rule-scripts, and this paqad-ai does not export it. Fix: install a paqad-ai that does, or update scripts/rules.mjs to what it exports now.`
}

const main = async () => {
  const root = resolve(process.argv[2] ?? process.cwd())
  const paqad = await loadRuleScripts(root).catch(() => null)
  const refusal = paqad === null ? INSTALL_SENTENCE : missingCalls(paqad)
  if (refusal !== null) {
    process.stderr.write(`${refusal}\n`)
    return 2
  }
  const map = paqad.loadRuleScriptMap(root)
  if (map === null) {
    process.stderr.write(`npm run rules found no ${MAP} in ${root}. Run paqad-ai rules compile.\n`)
    return 2
  }
  const files = trackedFiles(root)
  const registered = map.rules.flatMap((rule) => rule.scripts.map((script) => script.path))
  const nothing = nothingToCheck(root, files, registered)
  if (nothing !== null) {
    process.stderr.write(`${nothing}\n`)
    return 2
  }
  const { results } = await freshRun(paqad, root, {
    projectRoot: root,
    scriptTimeoutMs: scriptTimeoutMs(),
    mode: 'warn',
    changedFiles: files,
    wholeTreeGlobs: files.map(asGlob),
  })
  const findings = findingLines(results)
  const problems = scriptLines(paqad, root, { registered, results })
  const unjudged = mapProblems(paqad, root, { map, digestOf: await loadPaqadDigest(root) })
  report('Fix the map, not the code: the map or the lock is out of step.', unjudged)
  report('Fix the script, not the code: a script crashed or misjudged its fixtures.', problems)
  report('Fix the code: findings in the tracked tree.', findings)
  if (findings.length + problems.length + unjudged.length > 0) return 1
  const counted = `${String(registered.length)} scripts over ${String(files.length)} tracked files`
  process.stdout.write(`npm run rules: ${counted}, no findings, every fixture judged right.\n`)
  return 0
}

process.exitCode = await main().catch((error) => {
  process.stderr.write(`${error.message}\n`)
  return 2
})
