import assert from 'node:assert/strict'
import { execFile, execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

import { checkStricter, type CryptoReport } from '@baori/contract/crypto'

import { cryptoLines } from '../packages/baori/src/cli/crypto/crypto-text.js'

import { GO_PROOF_LIMIT_MS } from './go-proofs/runner.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const RULE = '.paqad/scripts/rules/baori/security-by-default/005-crypto-through-jobs.mjs'

/** Every file in the working tree that is tracked or new and not ignored. */
const tree = (): string[] =>
  execFileSync('git', ['ls-files', '-co', '--exclude-standard', '-z'], {
    cwd: root,
    encoding: 'utf8',
    maxBuffer: 1 << 28,
  })
    .split('\0')
    .filter((file) => file !== '')

interface Finding {
  readonly file: string
  readonly line: number
  readonly message: string
}

/** The crypto rule run over the given files, as the rules check runs it. */
const ruleFindings = (files: string[]): Finding[] => {
  const input = JSON.stringify({ projectRoot: root, files })
  const out = execFileSync(process.execPath, [join(root, RULE)], { input, maxBuffer: 1 << 28 })
  return (JSON.parse(out.toString()) as { findings: Finding[] }).findings
}

const show = (found: Finding[]): string =>
  found.map((one) => `${one.file}:${String(one.line)}`).join(', ')

// @obligation AC-6
void test('AC-6: no non-test file outside the crypto job homes and the vendor list uses a banned crypto import or call', () => {
  const files = tree()
  assert.ok(files.length > 1000, 'the tree was listed')
  const found = ruleFindings(files)
  assert.deepEqual(found, [], `banned crypto use in ${show(found)}`)
  const scratch = mkdtempSync(join(tmpdir(), 'baori-rule-'))
  try {
    for (const file of ['app/leak.go', 'runtime/internal/cryptojob/own.go']) {
      mkdirSync(join(scratch, file, '..'), { recursive: true })
      writeFileSync(join(scratch, file), 'package x\n\nimport "crypto/hmac"\n')
    }
    const input = JSON.stringify({
      projectRoot: scratch,
      files: ['app/leak.go', 'runtime/internal/cryptojob/own.go'],
    })
    const out = execFileSync(process.execPath, [join(root, RULE)], { input })
    const seen = (JSON.parse(out.toString()) as { findings: Finding[] }).findings
    assert.deepEqual(
      seen.map((one) => one.file),
      ['app/leak.go'],
    )
  } finally {
    rmSync(scratch, { recursive: true, force: true })
  }
})

// @obligation AC-13
void test('AC-13: the crypto rule passes on the tree, and its rule id is the registered RL-4301', () => {
  const script = readFileSync(join(root, RULE), 'utf8')
  assert.match(script, /^\/\/ rule_id: RL-4301$/mu)
  assert.match(script, /rule_id: 'RL-4301'/u)
  assert.deepEqual(ruleFindings(tree()), [])
})

const BANNED = /quantum[- ]proof|unbreakable|most secure/iu

/**
 * Where customer-readable words live: documents, READMEs, the CLI and view strings, schemas, and Go sentences. The
 * build instructions and the decision log are written for the people who build Baori, and the log quotes the banned
 * words when it records this very criterion.
 */
const readable = (file: string): boolean => {
  if (/(^|\/)(node_modules|dist|__fixtures__|\.paqad|\.claude)\//u.test(file)) return false
  if (/(\.test\.|_test\.go$|(^|\/)test\/)/u.test(file)) return false
  if (file.startsWith('docs/instructions/') || file === 'docs/decisions-during-build.md')
    return false
  if (/(^|\/)README[^/]*\.md$/u.test(file) || /^docs\/.*\.md$/u.test(file)) return true
  if (/^packages\/contract\/(schema|crypto)\/.*\.json$/u.test(file)) return true
  if (/^packages\/(baori\/src\/cli|view\/src)\/.*\.(ts|tsx)$/u.test(file)) return true
  return /^runtime\/.*\.go$/u.test(file) || file.endsWith('sealed-format.md')
}

// @obligation AC-76
void test('AC-76: none of "quantum-proof", "unbreakable" or "most secure" is in customer-readable text', () => {
  const files = tree().filter(readable)
  assert.ok(
    files.some((file) => file.endsWith('sealed-format.md')),
    'sealed-format.md is scanned',
  )
  assert.ok(
    files.some((file) => file.startsWith('packages/view/src/')),
    'the view strings are scanned',
  )
  const bad = files.filter((file) => BANNED.test(readFileSync(join(root, file), 'utf8')))
  assert.deepEqual(bad, [])
})

// @obligation AC-77
void test('AC-77: a stricter setting is accepted and shows in the crypto output', () => {
  const result = checkStricter({ floor: '2026.12', requestLocks: 2 })
  assert.equal(result.ok, true)
  assert.deepEqual(result.compiled, { floor: '2026.12', requestLocks: 2 })
  const report = {
    suite: '2026.12',
    floor: '2026.12',
    effectiveFloor: '2026.12',
    jobs: [],
    stillAccepted: [],
    vendorSchemes: [],
    spare: null,
    spareText: 'no spare yet',
    connections: [],
    keys: [],
    relock: { running: false, keyId: null, remaining: 0 },
    singleLockRecords: 0,
    keyStore: { backend: 'filestore', persistent: true },
    strict: { floor: '2026.12', requestLocks: 2 },
    generatedAt: '2026-12-08T00:00:00Z',
  } satisfies CryptoReport
  assert.ok(
    cryptoLines(report).some((line) => line.includes('floor 2026.12, 2 request lock(s)')),
    'baori crypto shows the stricter setting',
  )
})

const CRYPTO_PACKAGES = [
  './internal/cryptojob/...',
  './internal/dsse/...',
  './internal/egret/...',
  './internal/peers/...',
  './internal/memory/...',
  './cmd/guard/cryptowire/...',
]

/** Runs one go command in runtime/ and gives what it printed, or fails with its output. */
const go = async (...args: string[]): Promise<string> => {
  const { stdout, stderr } = await promisify(execFile)('go', args, {
    cwd: join(root, 'runtime'),
    maxBuffer: 1 << 28,
    timeout: GO_PROOF_LIMIT_MS,
  })
  return `${stdout}${stderr}`
}

/**
 * Every build tag set the Go files under runtime/ are written for. A file behind a tag is skipped by a plain build, so
 * each set gets its own go vet or a signature change can leave its tests unbuildable until a tagged CI job runs them.
 */
const GO_BUILD_TAG_SETS = [
  'dockerproofs,s14',
  'swapdrill',
  'awssandbox,awssandboxopen',
  'deploytest',
  'livesmoke',
  'testclock',
] as const

/** Build constraint words that name a platform or toolchain, not a build tag set of ours. */
const PLATFORM_WORDS = new Set([
  'unix',
  'linux',
  'darwin',
  'windows',
  'cgo',
  'ignore',
  'amd64',
  'arm64',
])

/** Every tag a //go:build line under runtime/ names, platform words and go versions left out. */
const goBuildTags = (): Set<string> => {
  const tags = new Set<string>()
  for (const file of tree().filter((name) => name.startsWith('runtime/') && name.endsWith('.go'))) {
    const line = /^\/\/go:build (.+)$/mu.exec(readFileSync(join(root, file), 'utf8'))?.[1] ?? ''
    for (const word of line.match(/[\w.]+/gu) ?? [])
      if (!PLATFORM_WORDS.has(word) && !/^go1\.\d+$/u.test(word)) tags.add(word)
  }
  return tags
}

// @obligation AC-11
void test('AC-11: every build tag a Go file under runtime/ uses is in a vetted tag set', () => {
  const listed = new Set(GO_BUILD_TAG_SETS.flatMap((set) => set.split(',')))
  const found = goBuildTags()
  const unlisted = [...found].filter((tag) => !listed.has(tag))
  assert.deepEqual(
    unlisted,
    [],
    `add the new build tags to GO_BUILD_TAG_SETS: ${unlisted.join(', ')}`,
  )
  const unused = [...listed].filter((tag) => !found.has(tag))
  assert.deepEqual(
    unused,
    [],
    `no Go file uses these listed build tags any more: ${unused.join(', ')}`,
  )
})

// @obligation AC-11
void test(
  'AC-11: every Go package and its tests still compile under every tag set and the crypto-touched packages pass',
  { timeout: GO_PROOF_LIMIT_MS * (2 + GO_BUILD_TAG_SETS.length) },
  async () => {
    await go('vet', './...')
    for (const tags of GO_BUILD_TAG_SETS) await go('vet', '-tags', tags, './...')
    const out = await go('test', '-count=1', ...CRYPTO_PACKAGES)
    assert.doesNotMatch(out, /^(FAIL|--- FAIL|panic:)/mu)
    for (const want of ['internal/cryptojob', 'internal/dsse', 'internal/memory', 'cryptowire'])
      assert.match(out, new RegExp(`^ok\\s+\\S*${want}`, 'mu'), `${want} ran and passed`)
  },
)
