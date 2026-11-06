#!/usr/bin/env node
import { execFileSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync, realpathSync, rmSync } from 'node:fs'
import { homedir } from 'node:os'
import { delimiter, dirname, join, relative, resolve } from 'node:path'
import process from 'node:process'
import { pathToFileURL } from 'node:url'

const INSTALL_SENTENCE =
  'npm run rules needs paqad-ai and found it neither on PATH nor through ' +
  '.paqad/framework-path.txt. Install it with `npm install -g paqad-ai`, then run this again.'
const MAP = 'docs/instructions/rules/rule-script-map.yml'
const SCRIPTS = '.paqad/scripts/rules'
const LEFT_OUT = /^\.paqad\/scripts\/rules\/(.*\/)?__fixtures__\/|\.woff2$/
const NOT_SCRIPTS = new Set(['__fixtures__', '.cache', '.history'])

const packageAbove = (start) => {
  let dir = start
  for (;;) {
    const manifest = join(dir, 'package.json')
    if (existsSync(manifest) && JSON.parse(readFileSync(manifest, 'utf8')).name === 'paqad-ai') {
      return dir
    }
    if (dirname(dir) === dir) return null
    dir = dirname(dir)
  }
}

const onPath = () =>
  (process.env.PATH ?? '')
    .split(delimiter)
    .filter(Boolean)
    .map((dir) => join(dir, 'paqad-ai'))
    .filter((bin) => existsSync(bin))
    .map((bin) => dirname(realpathSync(bin)))

const fromFrameworkPath = (root) => {
  const pointer = join(root, '.paqad/framework-path.txt')
  if (!existsSync(pointer)) return []
  const path = readFileSync(pointer, 'utf8').trim().replace(/^~/, homedir())
  return existsSync(path) ? [realpathSync(path)] : []
}

const loadRuleScripts = async (root) => {
  for (const start of [...onPath(), ...fromFrameworkPath(root)]) {
    const dir = packageAbove(start)
    if (dir === null) continue
    const entry = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8')).exports?.[
      './rule-scripts'
    ]?.import
    if (entry !== undefined) return import(pathToFileURL(join(dir, entry)).href)
  }
  return null
}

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

// paqad reuses a report while listed files and scripts match; that hides a removed typescript.
const freshRun = (paqad, root, options) => {
  const first = paqad.runRuleScripts(options)
  if (first.from_cache === true) rmSync(join(root, SCRIPTS, '.cache/report.json'), { force: true })
  return first.from_cache === true ? paqad.runRuleScripts(options) : first
}

const main = async () => {
  const root = resolve(process.argv[2] ?? process.cwd())
  const paqad = await loadRuleScripts(root).catch(() => null)
  if (paqad === null) {
    process.stderr.write(`${INSTALL_SENTENCE}\n`)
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
  const { results } = freshRun(paqad, root, {
    projectRoot: root,
    mode: 'warn',
    changedFiles: files,
    wholeTreeGlobs: files.map(asGlob),
  })
  const findings = findingLines(results)
  const problems = scriptLines(paqad, root, { registered, results })
  report('Fix the script, not the code: a script crashed or misjudged its fixtures.', problems)
  report('Fix the code: findings in the tracked tree.', findings)
  if (findings.length + problems.length > 0) return 1
  const counted = `${String(registered.length)} scripts over ${String(files.length)} tracked files`
  process.stdout.write(`npm run rules: ${counted}, no findings, every fixture judged right.\n`)
  return 0
}

process.exitCode = await main()
