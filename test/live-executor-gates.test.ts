// @obligation AC-48
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { goProof } from './go-proofs/runner.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const rules = '.paqad/scripts/rules/baori'

const git = (...args: string[]): string =>
  spawnSync('git', args, { cwd: root, encoding: 'utf8', maxBuffer: 2 ** 26 }).stdout.trim()

const START = 'e6f780427dea8ca8fdb7dd9b32e7454bda4140a4'
const END = '98ce4a97038466e6609128856b7350f3d7ebba05'

const changed = (): string[] =>
  git('diff', '--name-only', '--diff-filter=d', START, END, '--', '.', ':!.paqad')
    .split('\n')
    .filter((file) => file !== '')

const findingsOf = (script: string, files: readonly string[]): unknown[] => {
  const done = spawnSync(process.execPath, [join(root, rules, script)], {
    cwd: root,
    encoding: 'utf8',
    input: JSON.stringify({ projectRoot: root, files }),
    maxBuffer: 2 ** 26,
  })
  assert.equal(done.status, 0, `${script}: ${done.stderr}`)
  return (JSON.parse(done.stdout) as { findings: unknown[] }).findings
}

void test('AC-48: the files this change touches hold no code comment, no em dash and no folder over its size', () => {
  const files = changed()
  assert.ok(files.length > 0, 'this change touches no file')
  for (const script of [
    'code-shape/001-no-code-comments-ts.mjs',
    'code-shape/002-no-code-comments-go.mjs',
    'code-shape/003-directory-size.mjs',
    'constitution/001-no-em-dash.mjs',
  ])
    assert.deepEqual(findingsOf(script, files), [], script)
})

const goCodeLines = (text: string): number =>
  text.split('\n').filter((line) => line.trim() !== '' && !line.trim().startsWith('//')).length

void test('AC-48: no Go file this change touches has over 300 lines of code and more than it had on main', () => {
  const grown = changed().filter((file) => {
    if (!file.endsWith('.go')) return false
    const now = goCodeLines(git('show', `${END}:${file}`))
    return now > 300 && now > goCodeLines(git('show', `${START}:${file}`))
  })
  assert.deepEqual(grown, [])
})

void test('AC-46: the gates keep -race and the coverage floor, and the rule runners pass', () => {
  const scripts = (
    JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')) as {
      scripts: Record<string, string>
    }
  ).scripts
  assert.match(scripts['test:go'] ?? '', /go test -race .*go-coverage-floor\.mjs/u)
  assert.match(scripts.test ?? '', /npm run test:go/u)
  assert.equal(scripts.rules, 'node scripts/rules.mjs')
  const runner = readFileSync(join(root, 'test/rules-runner.test.ts'), 'utf8')
  const green = runner.split("void test('AC-2: the finished branch has no finding")[1] ?? ''
  const body = green.split('void test(')[0] ?? ''
  assert.match(body, /spawnSync\(process\.execPath, \['scripts\/rules\.mjs'\]/u)
  assert.match(body, /assert\.equal\(status, 0, stdout \+ stderr\)/u)
})

void test(
  'AC-52: the MCP client and source sync tests pass unchanged now that they dial through the fence',
  goProof(
    'internal/connector/TestAClientSendsTheTokenAndHeadersFromTheEnvironmentAndTheFile',
    'internal/connector/TestInv2TheTokenLeavesOnlyForAHostTheConnectionLists',
    'internal/connector/TestFR18ARedirectToADeclaredHostIsFollowedWithoutTheCredential',
    'internal/connector/TestAC34ARateLimitedSourceIsWaitedForAsToldAndRetriedABoundedNumberOfTimes',
    'cmd/guard/mcpcmd/TestMcpListPrintsTheToolListAndTheVersion',
    'cmd/guard/mcpcmd/TestMcpCallRunsTheToolOnceWithTheArgumentsFromStandardInput',
    'cmd/guard/TestFR9ALiveGuardReadsAConnectionSourceThroughItsPackageAndAFolderFromTheProject',
  ),
)
