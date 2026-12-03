// @obligation AC-38
import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { test } from 'node:test'

import * as contract from '../src/index.js'
import type {
  ChangeClass,
  ChangeRow,
  Classed,
  CodeSettingsRefusalCode,
  CodeSettingsResult,
  ConfigChange,
  Fit,
  FitRefusal,
  FitRefusalCode,
  SettingRefusal,
  SettingRefusalCode,
  SettingsChecked,
  SettingsProblem,
  SettingsProblemCode,
} from '../src/index.js'

const src = new URL('../src/', import.meta.url)
const read = (url: URL): string => readFileSync(url, 'utf8')
const importsOf = (text: string): string[] =>
  [...text.matchAll(/^\s*(?:import|export)\b[^'"]*?from\s+'([^']+)'/gm)].map((m) => String(m[1]))

/** Every module the file imports at run time or by type, followed through relative paths. */
function graphOf(entry: URL): Map<string, string[]> {
  const seen = new Map<string, string[]>()
  const visit = (file: URL): void => {
    if (seen.has(file.href)) return
    const specifiers = importsOf(read(file))
    seen.set(file.href, specifiers)
    for (const one of specifiers.filter((s) => s.startsWith('.'))) {
      const next = new URL(one.replace(/\.js$/, '.ts'), file)
      if (existsSync(next)) visit(next)
    }
  }
  visit(entry)
  return seen
}

void test('AC-38: every settings function is reachable from the package main entry', () => {
  const functions = [
    'declarationOf',
    'valueProblem',
    'durationSeconds',
    'measureOf',
    'frameworkStart',
    'sameValue',
    'classifyChange',
    'classifyConfigChange',
    'needsOwner',
    'checkCodeSettings',
    'readCodeSettings',
    'checkConfigVersion',
    'readConfigVersion',
    'codeSettingsOf',
    'fitOf',
    'signConfigVersion',
    'verifyConfigVersion',
    'checkLearningSettings',
  ] as const
  for (const name of functions) assert.equal(typeof contract[name], 'function', name)
  assert.ok(Array.isArray(contract.settingTable))
  assert.ok(Array.isArray(contract.settingsProblemCodes))
})

void test('AC-38: the settings types are reachable from the package main entry', () => {
  const refusal: FitRefusal = {
    code: 'host-not-candidate' satisfies FitRefusalCode,
    sentence: 'x.',
  }
  const fit: Fit = { ok: false, refusals: [refusal] }
  const setting: SettingRefusal = {
    code: 'wrong-type' satisfies SettingRefusalCode,
    sentence: 'x.',
  }
  const code: CodeSettingsRefusalCode = 'release-not-verified'
  const result: CodeSettingsResult = { ok: false, code, sentence: 'x.' }
  const change: ChangeClass = 'widening'
  const classed: Classed = { ok: true, class: change }
  const row: ChangeRow = { key: 'pause', class: change }
  const config: ConfigChange = { ok: true, rows: [row], class: change, needsOwner: true }
  const problem: SettingsProblem = {
    code: 'settings-duplicate' satisfies SettingsProblemCode,
    path: '/values/0',
    message: 'x.',
  }
  const checked: SettingsChecked<unknown> = { ok: false, problems: [problem] }
  assert.deepEqual(
    [fit.ok, setting.code, result.ok, classed.ok, config.ok, checked.ok],
    [false, 'wrong-type', false, true, true, false],
  )
})

void test('AC-38: the main entry re-exports the settings through one line of the src/settings barrel', () => {
  const lines = read(new URL('index.ts', src))
    .split('\n')
    .filter((line) => line.includes('./settings/'))
  assert.deepEqual(lines, ["export * from './settings/index.js'"])
  const barrel = importsOf(read(new URL('settings/index.ts', src)))
  for (const module of [
    'settings',
    'declarations',
    'documents',
    'classify',
    'code-settings',
    'fit',
  ])
    assert.ok(barrel.includes(`./${module}.js`), module)
  assert.ok(barrel.includes('./config-signing.js'))
})

void test('AC-38: the main entry imports no Sigstore module, and config-signing.ts does not import keyless.ts', () => {
  const graph = graphOf(new URL('index.ts', src))
  const files = [...graph.keys()]
  assert.ok(files.some((file) => file.endsWith('/settings/fit.ts')))
  assert.ok(files.some((file) => file.endsWith('/settings/config-signing.ts')))
  for (const [file, specifiers] of graph) {
    assert.ok(!specifiers.some((one) => one.startsWith('@sigstore/')), file)
    assert.ok(!/\/signing\/(keyless|bundle|index)\.ts$/.test(file), file)
  }
  const signing = importsOf(read(new URL('settings/config-signing.ts', src)))
  assert.ok(!signing.some((one) => one.includes('keyless')))
})
