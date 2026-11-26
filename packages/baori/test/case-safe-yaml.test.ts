import assert from 'node:assert/strict'
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { createCaseFiles } from '../src/case/case-store.js'
import { safeCaseYaml } from '../src/case/safe-yaml.js'
import { caseId, codeOf, emailScanner, projectFolder } from './egret/case-support.js'

const valid = readFileSync(join(import.meta.dirname, '__fixtures__', 'seams', 'case.yaml'), 'utf8')
const withBlock = `${valid}scrub:\n  scanned_at: "2026-11-24T13:51:02Z"\n  scanner: s\n  scanner_version: "1"\n  replaced: []\ncreated_at: "2026-11-24T13:51:02Z"\n`

const unsafe: Record<string, string> = {
  'an anchor': 'a: &x 1\nb: 2\n',
  'an alias': 'a: &x 1\nb: *x\n',
  'a custom tag': 'a: !custom 1\n',
  'a standard tag': 'a: !!str 1\n',
  'a second document': 'a: 1\n---\nb: 2\n',
  'a python tag on a value': 'a: !!python/object:os.system x\n',
  'a local tag on a text value': 'a: !foo x\n',
  'a binary tag on a value': 'a: !!binary aGVsbG8=\n',
  'a tag on a key': '!!str a: 1\n',
  'an anchor on a key': '&k a: 1\n',
  'an anchor on a list': 'a: &l [1]\n',
  'a tag on a list': 'a: !!seq [1]\n',
  'a %TAG directive': '%TAG !e! tag:example.com,2000:\n---\na: !e!foo 1\n',
  'a %YAML directive': '%YAML 1.2\n---\na: 1\n',
  'a CR line ending': 'a: 1\r\nb: 2\r\n',
  'a byte-order mark': '﻿a: 1\n',
  'a key that is not text': '? [1]\n: 2\n',
  'an infinite number': 'a: .inf\n',
  'text that is not YAML': 'a: [1\n',
  'an empty file': '# nothing\n',
}

for (const [name, text] of Object.entries(unsafe)) {
  // @obligation AC-64
  void test(`readCase refuses a case file with ${name} with case-yaml-unsafe (AC-64)`, async () => {
    const root = projectFolder()
    mkdirSync(join(root, '.baori', 'cases'), { recursive: true })
    writeFileSync(join(root, '.baori', 'cases', `${caseId}.yaml`), text)
    const files = createCaseFiles({ root, scanner: emailScanner })
    assert.equal(await codeOf(() => files.read(caseId, 'real')), 'case-yaml-unsafe')
  })
}

// @obligation AC-64
void test('the safe reader refuses a file over 256 KiB with case-yaml-unsafe (AC-64)', async () => {
  assert.equal(
    await codeOf(() => safeCaseYaml(`a: ${'x'.repeat(256 * 1024)}\n`)),
    'case-yaml-unsafe',
  )
})

// @obligation AC-64
void test('the safe reader reads one plain document and keeps version numbers as text (AC-64)', () => {
  const read = safeCaseYaml(valid) as { schema_version: string; input: { order: string } }
  assert.equal(read.schema_version, '1.0.0')
  assert.equal(read.input.order, 'made-up-order')
})

// @obligation AC-64
void test('readCase refuses a file that does not match the case schema or names another id (AC-64)', async () => {
  const root = projectFolder()
  mkdirSync(join(root, '.baori', 'cases'), { recursive: true })
  const path = join(root, '.baori', 'cases', `${caseId}.yaml`)
  const files = createCaseFiles({ root, scanner: emailScanner })
  writeFileSync(path, valid)
  assert.equal(await codeOf(() => files.read(caseId, 'real')), 'case-yaml-unsafe')
  writeFileSync(path, withBlock.replace(caseId, 'C-01M89HTRXP29V1Q0SWGP814FR6'))
  assert.equal(await codeOf(() => files.read(caseId, 'real')), 'case-yaml-unsafe')
  writeFileSync(path, withBlock)
  assert.equal((await files.read(caseId, 'real')).id, caseId)
})

// @obligation AC-64
void test('the case reader does not import yamlOf (AC-64)', () => {
  for (const file of ['safe-yaml.ts', 'case-store.ts']) {
    const source = readFileSync(join(import.meta.dirname, '..', 'src', 'case', file), 'utf8')
    assert.equal(/yamlOf\(|yaml-text/u.test(source), false)
  }
})

// @obligation AC-64
void test('the safe reader refuses a document nested so deep the parser gives up (AC-64)', async () => {
  const deep = `a: ${'['.repeat(200000)}`
  assert.equal(await codeOf(() => safeCaseYaml(deep)), 'case-yaml-unsafe')
})

// @obligation AC-64
void test('the safe reader refuses a tag or anchor on every kind of node, keys included (AC-64)', async () => {
  for (const text of [
    'a: !!binary aGVsbG8=\n',
    'a:\n  b: !!str x\n',
    'a:\n  - !!int 1\n',
    '? !!str k\n: 1\n',
    'a: !!map {b: 1}\n',
    'a:\n  &n b: 1\n',
  ])
    assert.equal(await codeOf(() => safeCaseYaml(text)), 'case-yaml-unsafe', text)
})
