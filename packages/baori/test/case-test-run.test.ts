import assert from 'node:assert/strict'
import { rmSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { loadAttacks } from '../src/case-test/attacks.js'
import { freezeCase } from '../src/case-test/freeze.js'
import { localGateOf } from '../src/case-test/local-gate.js'
import { reportLines } from '../src/case-test/report.js'
import { runFrozenCases, screenAttacker, screenRunner } from '../src/case-test/run-case.js'
import { testCommand } from '../src/cli/test/test-command.js'
import { testFlagsOf } from '../src/cli/test/test-flags.js'
import { casePathsOf } from '../src/seams/case.js'
import { buildGuard } from '../src/cli/guard-process.js'
import { caseId, libraryWith, pauses, projectWithCase } from './egret/case-test-support.js'
import { keep } from './cli-support.js'

const clock = (): Date => new Date('2026-11-26T10:00:00Z')
const seams = { buildGuard, cases: { clock, runCase: pauses } }

async function frozen(real = true) {
  const project = projectWithCase(real)
  const library = await loadAttacks({ clock })
  if (!real) return { ...project, library }
  await freezeCase({ root: project.root, id: caseId, library, clock })
  return { ...project, library }
}

// @obligation AC-12
void test('AC-12: a fresh clone with no .baori/cases runs every frozen case test on the made-up copy and passes', async () => {
  const project = await frozen()
  try {
    rmSync(join(project.root, '.baori', 'cases'), { recursive: true })
    const io = keep(project.root)
    assert.equal(await testCommand(testFlagsOf([]), io, seams), 0)
    assert.ok(io.lines.some((line) => line.includes('on the made-up copy')))
  } finally {
    project.drop()
  }
})

// @obligation AC-16
void test('AC-16: baori test names the case fingerprint, baori-attacks and its version, and runs each attack fixture', async () => {
  const project = await frozen()
  try {
    const io = keep(project.root)
    assert.equal(await testCommand(testFlagsOf([]), io, seams), 0)
    const text = io.lines.join('\n')
    assert.match(text, /baori-attacks 1\.0\.0/)
    assert.match(text, /on the real copy, case sha256:[0-9a-f]{64}/)
    assert.match(text, /4 of 4 attack fixtures passed/)
  } finally {
    project.drop()
  }
})

// @obligation AC-16
void test('AC-16: --json prints the report, --made-up forces the made-up copy and records the serial', async () => {
  const project = await frozen()
  try {
    const io = keep(project.root)
    assert.equal(await testCommand(testFlagsOf(['--made-up', '--json']), io, seams), 0)
    const report = JSON.parse(io.lines.join('\n')) as {
      cases: { copy: string }[]
      library: { name: string }
    }
    assert.equal(report.cases[0]?.copy, 'made-up')
    assert.equal(report.library.name, 'baori-attacks')
  } finally {
    project.drop()
  }
})

// @obligation AC-15
void test('AC-15: baori test refuses an edited frozen case with case-frozen, and --freeze freezes and prints the fingerprint', async () => {
  const project = projectWithCase()
  try {
    const io = keep(project.root)
    assert.equal(await testCommand(testFlagsOf(['--freeze', caseId]), io, seams), 0)
    assert.match(io.lines.join('\n'), /Froze C-.* on case sha256:/)
    const { writeFileSync } = await import('node:fs')
    writeFileSync(join(project.root, casePathsOf(caseId).real), 'changed: true\n')
    await assert.rejects(testCommand(testFlagsOf([]), keep(project.root), seams), {
      code: 'case-frozen',
    })
  } finally {
    project.drop()
  }
})

// @obligation AC-16
void test('AC-16: a failing case and a failing attack make the exit code 1 and are named', async () => {
  const project = await frozen()
  try {
    const failing = await runFrozenCases({
      root: project.root,
      library: project.library,
      madeUpOnly: false,
      runCase: screenRunner,
      runAttack: () => Promise.resolve('passed'),
    })
    assert.equal(failing.passed, false)
    const text = reportLines(failing).join('\n')
    assert.match(text, /FAIL C-/)
    assert.match(text, /FAIL attack case-body-injection 1\.0\.0 .* expected refused, got passed/)
    const missing = await runFrozenCases({
      root: project.root,
      library: { ...project.library, fixtures: [] as never },
      madeUpOnly: true,
      runCase: pauses,
      runAttack: screenAttacker,
    })
    assert.ok(missing.attacks.every((one) => one.got === 'missing' && !one.passed))
    const io = keep(project.root)
    const code = await testCommand(testFlagsOf([]), io, {
      buildGuard,
      cases: { clock, runCase: screenRunner },
    })
    assert.equal(code, 1)
  } finally {
    project.drop()
  }
})

// @obligation AC-16
void test('AC-16: with nothing frozen baori test says how to freeze a case; the flags refuse what they do not know', async () => {
  const project = await frozen(false)
  try {
    const io = keep(project.root)
    assert.equal(await testCommand(testFlagsOf([]), io, seams), 0)
    assert.match(io.lines.join('\n'), /Freeze one with baori test --freeze <case-id>/)
    assert.throws(() => testFlagsOf(['--fast']), /baori test has no --fast/)
    assert.throws(() => testFlagsOf(['--freeze']), /--freeze needs a case id/)
    await assert.rejects(
      testCommand(testFlagsOf(['--scale', '--freeze', caseId]), io, seams),
      /--scale or --freeze, not both/,
    )
  } finally {
    project.drop()
  }
})

// @obligation AC-16
void test('AC-16: the local gate counts the case tests and attack fixtures, running on the made-up copy', async () => {
  const project = await frozen()
  try {
    const gate = localGateOf({
      checks: () => Promise.resolve({ passed: 1, failed: 0 }),
      clock,
      runCase: pauses,
    })
    assert.deepEqual(await gate(project.root), {
      checks: { passed: 1, failed: 0 },
      case_tests: { passed: 1, failed: 0 },
      attack_fixtures: { passed: 4, failed: 0 },
    })
  } finally {
    project.drop()
  }
})

// @obligation AC-66
void test('AC-66: the local gate refuses an expired library before it runs anything', async () => {
  const project = await frozen()
  try {
    const gate = localGateOf({
      checks: () => Promise.resolve({ passed: 0, failed: 0 }),
      clock: () => new Date('2030-01-01T00:00:00Z'),
    })
    await assert.rejects(gate(project.root), { code: 'attacks-expired' })
    const own = localGateOf({
      checks: () => Promise.resolve({ passed: 0, failed: 0 }),
      clock,
      library: libraryWith(project.root, { version: '1.0.0' }),
      runAttack: () => Promise.resolve('refused'),
    })
    assert.equal((await own(project.root)).case_tests.failed, 1)
  } finally {
    project.drop()
  }
})
