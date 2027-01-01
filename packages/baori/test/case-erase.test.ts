import assert from 'node:assert/strict'
import { existsSync, mkdirSync, readdirSync, readFileSync, statSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { createCaseFiles } from '../src/case/case-store.js'
import { eraseCommand, eraseFlagsOf } from '../src/cli/erase/erase-command.js'
import type { BuildError } from '../src/errors/BuildError.js'
import { casePathsOf } from '../src/seams/case.js'
import { caseId, emailScanner, madeUpCase, projectFolder } from './egret/case-support.js'

const other = 'C-01M89HTRXP29V1Q0SWGP814FR6'
const digest = `sha256:${'a'.repeat(64)}`

const put = (root: string, path: string, text: string): void => {
  mkdirSync(join(root, path, '..'), { recursive: true })
  writeFileSync(join(root, path), text)
}

async function seeded(): Promise<string> {
  const root = projectFolder()
  const files = createCaseFiles({ root, scanner: emailScanner })
  await files.save(madeUpCase(), 'real')
  await files.save(madeUpCase(), 'made-up')
  put(root, casePathsOf(caseId).caseTest, `{"case_id": "${caseId}"}`)
  put(root, 'tests/refund.eval.json', `{"case": "${caseId}"}`)
  put(root, 'tests/refund.test.ts', `// case-fingerprint: ${caseId} ${digest}\n`)
  put(root, `fixtures/${caseId}/input.json`, '{}')
  put(root, `.baori/receipts/RC-1.json`, `{"case": "${caseId}"}`)
  put(root, 'tests/other.test.ts', `// ${other}\n`)
  put(
    root,
    '.baori/frozen.json',
    JSON.stringify({
      cases: {
        [caseId]: { fingerprint: digest, case_test: digest, made_up: digest },
        [other]: { fingerprint: digest, case_test: digest, made_up: digest },
      },
    }),
  )
  return root
}

const find = (root: string, id: string): string[] => {
  const hits: string[] = []
  const walk = (folder: string): void => {
    for (const name of readdirSyncText(folder)) {
      const path = join(folder, name)
      if (name.includes(id)) hits.push(path)
      if (isDir(path)) walk(path)
      else if (readFileSync(path, 'utf8').includes(id)) hits.push(path)
    }
  }
  walk(root)
  return hits
}

const readdirSyncText = (folder: string): string[] => readdirSync(folder)
const isDir = (path: string): boolean => statSync(path).isDirectory()

const erase = async (root: string, args: string[], confirm?: (q: string) => Promise<boolean>) => {
  const out: string[] = []
  const err: string[] = []
  const io = {
    cwd: root,
    out: (line: string) => out.push(line),
    err: (line: string) => err.push(line),
  }
  const code = await eraseCommand(eraseFlagsOf(args), io, { confirm })
  return { code, out: out.join('\n'), err: err.join('\n') }
}

// @obligation AC-13
void test('erase case leaves no file naming the case and prints every removal (AC-13)', async () => {
  const root = await seeded()
  const result = await erase(root, ['case', caseId, '--yes'])
  assert.equal(result.code, 0)
  assert.deepEqual(find(root, caseId), [])
  for (const path of [
    casePathsOf(caseId).real,
    casePathsOf(caseId).madeUp,
    casePathsOf(caseId).caseTest,
    'tests/refund.eval.json',
    'tests/refund.test.ts',
    '.baori/receipts/RC-1.json',
  ])
    assert.equal(result.out.includes(`Removed ${path}`), true, path)
  assert.match(result.out, /frozen\.json/u)
})

// @obligation AC-13
void test('erase case says plainly that history needs the own rewrite and the fingerprint may remain in older bundles (AC-13)', async () => {
  const root = await seeded()
  const result = await erase(root, ['case', caseId, '--yes'])
  assert.match(result.out, /Git history is not touched.*your own step/u)
  assert.match(result.out, /signed release bundles.*keep the case id and fingerprint/u)
  assert.match(result.out, /source archive.*keeps the made-up copy/u)
})

// @obligation AC-13
void test('erase case leaves the files and freeze entry of another case alone (AC-13)', async () => {
  const root = await seeded()
  await erase(root, ['case', caseId, '--yes'])
  assert.equal(existsSync(join(root, 'tests/other.test.ts')), true)
  const record = JSON.parse(readFileSync(join(root, '.baori/frozen.json'), 'utf8')) as {
    cases: object
  }
  assert.deepEqual(Object.keys(record.cases), [other])
})

// @obligation AC-13
void test('erase case lists a file it will not delete and does not report done (AC-13)', async () => {
  const root = await seeded()
  put(root, 'notes.md', `see ${caseId}`)
  const result = await erase(root, ['case', caseId, '--yes'])
  assert.equal(result.code, 1)
  assert.match(result.err, /Still names the case: notes\.md/u)
  assert.equal(existsSync(join(root, 'notes.md')), true)
})

// @obligation AC-13
void test('erase case asks first, and deletes nothing without a yes (AC-13)', async () => {
  const root = await seeded()
  assert.equal((await erase(root, ['case', caseId])).code, 1)
  assert.equal((await erase(root, ['case', caseId], () => Promise.resolve(false))).code, 1)
  assert.equal(existsSync(join(root, casePathsOf(caseId).real)), true)
  assert.equal((await erase(root, ['case', caseId], () => Promise.resolve(true))).code, 0)
  assert.equal(existsSync(join(root, casePathsOf(caseId).real)), false)
})

// @obligation AC-13
void test('erase case of an unknown case says case-not-found, and bad flags and ids are refused (AC-13)', async () => {
  const root = projectFolder()
  await assert.rejects(
    erase(root, ['case', caseId, '--yes']),
    (e: BuildError) => e.code === 'case-not-found',
  )
  await assert.rejects(
    erase(root, ['case', '../x', '--yes']),
    (e: BuildError) => e.code === 'case-not-found',
  )
  for (const args of [
    [],
    ['case'],
    ['agent', caseId],
    ['case', caseId, 'x'],
    ['case', caseId, '--no'],
  ])
    assert.throws(
      () => eraseFlagsOf(args),
      (e: BuildError) => e.code === 'bad-flag',
    )
})

// @obligation AC-13
void test('erase case keeps a shared test naming other cases and lists it, lists build output, bundles and big files (AC-13)', async () => {
  const root = await seeded()
  put(root, 'tests/cases/index.test.ts', `// ${caseId}\n// ${other}\n`)
  put(root, 'dist/cases.js', `"${caseId}"`)
  put(root, '.baori/ship/1/release.json', `{"case_id": "${caseId}"}`)
  put(root, 'tests/big.fixture.bin', `${'x'.repeat(17 * 1024 * 1024)}${caseId}`)
  const result = await erase(root, ['case', caseId, '--yes'])
  assert.equal(result.code, 1)
  assert.ok(existsSync(join(root, 'tests/cases/index.test.ts')))
  assert.match(result.err, /Still names the case: tests\/cases\/index\.test\.ts/u)
  assert.match(result.err, /Still names the case: dist\/cases\.js/u)
  assert.ok(existsSync(join(root, 'dist/cases.js')))
  assert.match(
    result.out,
    /A signed release still names the case: \.baori\/ship\/1\/release\.json/u,
  )
  assert.equal(existsSync(join(root, 'tests/big.fixture.bin')), false)
})

void test('AC-15: a case only a signed bundle names is answered with that bundle, not case-not-found (B-173-R)', async () => {
  const root = projectFolder()
  put(root, '.baori/ship/1/release.json', `{"case_id": "${caseId}"}`)
  const result = await erase(root, ['case', caseId, '--yes'])
  assert.equal(result.code, 0)
  assert.match(
    result.out,
    /A signed release still names the case: \.baori\/ship\/1\/release\.json/u,
  )
  assert.match(result.out, /No file outside signed releases names case/u)
  assert.doesNotMatch(result.out, /Erased case/u)
  assert.ok(existsSync(join(root, '.baori/ship/1/release.json')))
})
