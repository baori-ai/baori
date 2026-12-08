// @obligation AC-9
// @obligation AC-55
// @obligation AC-56
// @obligation AC-57
import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { GO_PROOF_LIMIT_MS } from './go-proofs/runner.js'

// The swap drill lives behind the swapdrill build tag (runtime/internal/cryptojob/drill), so the shared goProof
// runner, which builds without it, cannot run it. These proofs run go themselves, one package at a time.

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const runtime = join(root, 'runtime')
const shippedSuite = join(root, 'packages/contract/crypto/crypto-suite.json')
const embeddedSuite = join(runtime, 'internal/cryptojob/suite/crypto-suite.json')
const drillPackage = './internal/cryptojob/drill/'
const refusal = 'release builds carry no swap-drill driver'

interface Ran {
  ok: boolean
  out: string
}

const go = (args: readonly string[]): Promise<Ran> =>
  new Promise((resolve) => {
    execFile(
      'go',
      args,
      { cwd: runtime, maxBuffer: 2 ** 26, timeout: GO_PROOF_LIMIT_MS },
      (error, stdout, stderr) => {
        resolve({ ok: error === null, out: `${stdout}${stderr}` })
      },
    )
  })

/** Runs tagged drill tests by name and requires each to pass. */
const drill = async (...names: readonly string[]): Promise<string> => {
  const ran = await go([
    'test',
    '-tags',
    'swapdrill',
    '-count=1',
    '-v',
    '-run',
    `^(${names.join('|')})$`,
    drillPackage,
  ])
  for (const name of names) assert.match(ran.out, new RegExp(`--- PASS: ${name} `, 'u'), ran.out)
  assert.ok(ran.ok, ran.out)
  return ran.out
}

/** A copy of the shipped crypto-suite.json with one field set; the shipped file is never changed. */
const suiteCopy = (group: string, field: string, value: string): string => {
  const file = JSON.parse(readFileSync(shippedSuite, 'utf8')) as Record<string, unknown>
  if (group === '') file[field] = value
  else (file[group] as Record<string, unknown>)[field] = value
  return JSON.stringify(file, null, 2)
}

/** Runs go with -overlay replacing the embedded crypto-suite.json by copy: the file changes, no code does. */
const withSuiteFile = async (copy: string, args: readonly string[]): Promise<Ran> => {
  const dir = mkdtempSync(join(tmpdir(), 'swap-drill-'))
  try {
    const file = join(dir, 'crypto-suite.json')
    const overlay = join(dir, 'overlay.json')
    writeFileSync(file, copy)
    writeFileSync(overlay, JSON.stringify({ Replace: { [embeddedSuite]: file } }))
    return await go([args[0] ?? 'test', '-overlay', overlay, ...args.slice(1)])
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}

const requestTest = 'TestAC9TheRequestJobSignsWithTheAlgorithmTheSuiteFileNames'

void test('AC-9: changing signing.request in crypto-suite.json makes the request job sign with ml-dsa-65, with no code change', async () => {
  const shipped = await drill(
    requestTest,
    'TestAC9ASuiteCopyNamingTheDrillDriverMakesTheJobUseItWithNoCodeChange',
  )
  assert.match(shipped, /the request job signed with ecdsa-p256-sha256/u)
  const changed = await withSuiteFile(suiteCopy('signing', 'request', 'ml-dsa-65'), [
    'test',
    '-tags',
    'swapdrill',
    '-count=1',
    '-v',
    '-run',
    `^${requestTest}$`,
    drillPackage,
  ])
  assert.ok(changed.ok, changed.out)
  assert.match(changed.out, /the request job signed with ml-dsa-65/u)
})

void test('AC-55: the swap drill swaps every job to the drill driver and back, and data sealed or signed before still opens', async () => {
  await drill('TestAC55EveryJobIsSwappedToTheDrillDriverAndBackAndDataMadeBeforeStillOpens')
})

void test('AC-56: the swap drill fails when one job’s registry wiring is broken', async () => {
  await drill('TestAC56OneJobsBrokenWiringFailsTheDrill')
})

void test('AC-57: a release build, and a drill build too, refuses at load a suite naming swap-drill in one sentence', async () => {
  const copy = suiteCopy('sealing', 'cipher', 'swap-drill')
  for (const tags of [[], ['-tags', 'swapdrill']]) {
    const ran = await withSuiteFile(copy, [
      'test',
      ...tags,
      '-count=1',
      '-run',
      '^TestAC5LoadReturnsTheShippedSuite$',
      './internal/cryptojob/suite/',
    ])
    assert.equal(ran.ok, false, ran.out)
    assert.match(
      ran.out,
      /Load: the crypto suite names swap-drill for sealing, but release builds carry no swap-drill driver; use the shipped suite\n/u,
    )
    assert.ok(ran.out.includes(refusal))
  }
})

void test('AC-57: the release commands, the cryptojob package and the guard binary carry no drill driver or suite hook', async () => {
  const deps = await go(['list', '-deps', './cmd/...'])
  assert.ok(deps.ok, deps.out)
  assert.ok(deps.out.includes('/internal/cryptojob\n'), 'go list read no cryptojob dependency')
  assert.ok(!deps.out.includes('cryptojob/drill'), 'a release command depends on the drill package')
  const files = await go([
    'list',
    '-e',
    '-f',
    '{{.ImportPath}} {{.GoFiles}}',
    './internal/cryptojob/',
    drillPackage,
  ])
  assert.match(files.out, /internal\/cryptojob \[.*jobs\.go.*\]/u)
  assert.ok(!files.out.includes('drillhook.go'), files.out)
  assert.match(files.out, /internal\/cryptojob\/drill \[doc\.go\]/u)
  const dir = mkdtempSync(join(tmpdir(), 'swap-drill-bin-'))
  try {
    const binary = join(dir, 'guard')
    const built = await go(['build', '-o', binary, './cmd/guard'])
    assert.ok(built.ok, built.out)
    const symbols = await go(['tool', 'nm', binary])
    assert.ok(symbols.ok, symbols.out.slice(0, 2000))
    assert.ok(
      symbols.out.includes('internal/cryptojob.ErrUnknownCipher'),
      'nm read no cryptojob symbols',
    )
    assert.ok(
      !symbols.out.includes('cryptojob/drill.'),
      'the guard binary carries the drill driver',
    )
    assert.ok(
      !symbols.out.includes('cryptojob.UseSuite'),
      'the guard binary carries the drill suite hook',
    )
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})
