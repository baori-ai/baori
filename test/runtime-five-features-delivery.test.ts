// @obligation AC-48
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import {
  closeSync,
  existsSync,
  mkdtempSync,
  openSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { goProof } from './go-proofs/runner.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const rules = '.paqad/scripts/rules/baori'
const BEFORE = '1741acfcfa26c5d27435d71eaceee3091fa831d9'
const END = 'e0ab1115aa26ee47bfd238bd69960e6ff302e090'

const git = (...args: string[]): { readonly ok: boolean; readonly out: string } => {
  const done = spawnSync('git', args, { cwd: root, encoding: 'utf8', maxBuffer: 2 ** 26 })
  return { ok: done.status === 0, out: done.stdout.trim() }
}

const changed = (filter: string, ...paths: string[]): string[] =>
  git('diff', '--name-only', `--diff-filter=${filter}`, BEFORE, END, '--', ...paths)
    .out.split('\n')
    .filter((file) => file !== '' && existsSync(join(root, file)))

void test('AC-58: test:go runs with -race and the coverage floor, on Node 25 or later, with no new Go module', () => {
  const manifest = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')) as {
    engines: { node: string }
    scripts: Record<string, string>
  }
  assert.match(manifest.scripts['test:go'] ?? '', /go test -race .*go-coverage-floor\.mjs/u)
  assert.match(manifest.scripts.test ?? '', /npm run test:go/u)
  assert.equal(manifest.engines.node, '>=25')
  assert.ok(Number(process.versions.node.split('.')[0]) >= 25, process.versions.node)
  assert.match(readFileSync(join(root, 'scripts/go-coverage-floor.mjs'), 'utf8'), /FLOOR = 95/u)
  const added = git('diff', '-U0', BEFORE, 'HEAD', '--', 'runtime/go.mod')
    .out.split('\n')
    .filter((line) => line.startsWith('+\t') && !line.endsWith('// indirect'))
    .map((line) => line.slice(1).trim().split(' ')[0])
  assert.deepEqual(added, [
    'github.com/go-sql-driver/mysql',
    'github.com/santhosh-tekuri/jsonschema/v6',
    'github.com/sigstore/sigstore-go',
  ])
})

const kept = (line: string): string => line.trim().replace(/, (async )?\(t?\) => \{$/u, '')

void test('AC-59: an earlier suite this branch edits keeps every test and assertion, or is named in the decisions log', () => {
  const log = readFileSync(join(root, 'docs/decisions-during-build.md'), 'utf8')
  const suites = changed('M', 'test', 'packages/*/test', 'examples/*/tests').filter((file) =>
    /\.test\.(ts|js)$/u.test(file),
  )
  assert.ok(suites.includes('test/lead-follow-up-play.test.ts'))
  const lost = suites.filter((file) => {
    const now = new Set(readFileSync(join(root, file), 'utf8').split('\n').map(kept))
    const gone = git('show', `${BEFORE}:${file}`)
      .out.split('\n')
      .map(kept)
      .some((line) => /^(void test\(|assert\.)/u.test(line) && !now.has(line))
    return gone && !log.includes(file)
  })
  assert.deepEqual(lost, [])
})

const server = (name: string): string => `internal/server/${name}`

void test(
  'AC-61: a planted key reaches no event, span, log or error on the paths of the five parts',
  goProof(
    'cmd/guard/TestAC5AKeyReflectedInA401NeverReachesTheSentence',
    'internal/models/compatible/TestAC5AReflectedKeyNeverReachesTheSentence',
    'internal/telemetry/TestAC12NoCanaryLeavesInAnyExportedByteWithCaptureContentOff',
    'internal/telemetry/TestAC17TheCollectorHeaderIsSentAndAppearsInNoSpanOrLog',
    server('TestAC61NoTeamsTokenReachesAnEventACardOrALog'),
    server('TestAC61NoSigningSecretReachesAnAnswerALogOrARunEventOnTheEventPaths'),
  ),
)

const findingsOf = (script: string, files: readonly string[]): { file: string }[] => {
  const dir = mkdtempSync(join(tmpdir(), 'baori-rule-input-'))
  const path = join(dir, 'input.json')
  writeFileSync(path, JSON.stringify({ projectRoot: root, files }))
  const input = openSync(path, 'r')
  const done = spawnSync(process.execPath, [join(root, rules, script)], {
    cwd: root,
    encoding: 'utf8',
    stdio: [input, 'pipe', 'pipe'],
    maxBuffer: 2 ** 26,
    timeout: 60_000,
  })
  closeSync(input)
  rmSync(dir, { recursive: true, force: true })
  assert.equal(done.status, 0, `${script}: ${done.stderr}`)
  return (JSON.parse(done.stdout) as { findings: { file: string }[] }).findings
}

const sourcesIn = (folder: string, at: string): number =>
  git('ls-tree', '--name-only', `${at}:${folder}`)
    .out.split('\n')
    .filter(
      (name) =>
        /\.(ts|mts|cts|tsx|go)$/u.test(name) && !/(\.d\.ts|\.test\.tsx?|_test\.go)$/u.test(name),
    ).length

const codeLines = (file: string): number =>
  readFileSync(join(root, file), 'utf8')
    .split('\n')
    .filter((line) => line.trim() !== '' && !line.trim().startsWith('//')).length

void test('AC-62: the changed files hold no code comment, no em dash, no Go file over 300 lines and no folder over its limit', () => {
  const files = changed('d', '.')
  assert.ok(files.length > 0, 'this branch changes no file')
  const scripts = [
    'code-shape/001-no-code-comments-ts.mjs',
    'code-shape/002-no-code-comments-go.mjs',
    'constitution/001-no-em-dash.mjs',
  ]
  assert.deepEqual(
    scripts.flatMap((script) => findingsOf(script, files)),
    [],
  )
  const long = files.filter((file) => file.endsWith('.go') && codeLines(file) > 300)
  assert.deepEqual(long, [])
  const grown = findingsOf('code-shape/003-directory-size.mjs', files)
    .map(({ file }) => dirname(file))
    .filter((folder) => sourcesIn(folder, END) > sourcesIn(folder, BEFORE))
  assert.deepEqual([...new Set(grown)], [])
})
