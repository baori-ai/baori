import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { erasedLines, judge, parseLcov } from '../scripts/coverage-floor.js'
import { packageRoot } from './bundle-support.js'

const lcov = (file: string, ...rows: readonly string[]): string =>
  [`SF:${file}`, ...rows, 'end_of_record'].join('\n')

const fullLines = Array.from({ length: 40 }, (_, at) => `DA:${String(at + 1)},1`).join('\n')
const noSource = (): string => 'export const a = 1\nexport const b = 2'

void test('AC-12: a file under the floor fails even when the total would pass', () => {
  const whole = lcov('src/state/good.ts', fullLines)
  const low = lcov('src/state/low.ts', 'DA:1,1\nDA:2,0')
  const said = judge(
    parseLcov(`${whole}\n${low}`),
    ['src/state/good.ts', 'src/state/low.ts'],
    noSource,
  )
  assert.deepEqual(said, ['src/state/low.ts has lines at 50.00, under 95'])
})

void test('AC-12: branches and functions are judged per file', () => {
  const file = lcov('src/data/a.ts', 'DA:1,1', 'BRDA:1,0,0,1\nBRDA:2,0,1,-', 'FNDA:0,f\nFNDA:1,g')
  assert.deepEqual(judge(parseLcov(file), ['src/data/a.ts'], noSource), [
    'src/data/a.ts has branches at 50.00, under 95',
    'src/data/a.ts has functions at 50.00, under 95',
  ])
})

void test('AC-12: a gated file no test loaded fails in a sentence', () => {
  assert.deepEqual(judge([], ['src/data/new.ts'], noSource), [
    'src/data/new.ts is left untested: no test loaded it',
  ])
})

void test('AC-12: a file that clears every figure owes nothing', () => {
  const file = lcov('src/data/a.ts', 'DA:1,1', 'BRDA:1,0,0,1', 'FNDA:1,g')
  assert.deepEqual(judge(parseLcov(file), ['src/data/a.ts'], noSource), [])
})

void test('AC-12: lines that hold only types or nothing are not counted against a file', () => {
  const source = [
    "import type { A } from './a.js'",
    '',
    'export interface B {',
    '  readonly c: string',
    '}',
    'export type D = string',
    'export const e = 1',
  ].join('\n')
  assert.deepEqual([...erasedLines(source)].sort(), [1, 2, 3, 4, 5, 6])
  const report = lcov('src/data/t.ts', 'DA:1,0\nDA:3,0\nDA:7,1')
  assert.deepEqual(
    judge(parseLcov(report), ['src/data/t.ts'], () => source),
    [],
  )
})

void test('AC-12: a comment and an arrow that spans lines and ran are not counted', () => {
  const source = [
    '/** A comment. */',
    'export const f = (a: string): string =>',
    '  a.trim()',
    'export const g = (a: string): string => a',
  ].join('\n')
  assert.deepEqual([...erasedLines(source, new Map([[2, 1]]))], [1, 2, 3])
})

const longArrow = (name: string): string =>
  [
    `export const ${name} = (a: number): number =>`,
    ...Array.from({ length: 38 }, (_, at) => `  a + ${String(at)} +`),
    '  a',
  ].join('\n')

const reportOfArrow = (file: string, count: number): string => {
  const lines = Array.from({ length: 40 }, (_, at) => `DA:${String(at + 1)},${String(count)}`)
  const called = Array.from({ length: 19 }, (_, at) => `FN:${String(at + 41)},f${String(at)}`)
  const counts = Array.from({ length: 19 }, (_, at) => `FNDA:1,f${String(at)}`)
  const after = Array.from({ length: 19 }, (_, at) => `DA:${String(at + 41)},1`)
  return lcov(
    file,
    'FN:1,long',
    ...called,
    `FNDA:${String(count)},long`,
    ...counts,
    ...lines,
    ...after,
  )
}

void test('AC-12: a long expression arrow no run called fails the lines figure, whatever the functions say', () => {
  const said = judge(parseLcov(reportOfArrow('src/state/s.ts', 0)), ['src/state/s.ts'], () =>
    longArrow('long'),
  )
  assert.deepEqual(said, ['src/state/s.ts has lines at 32.20, under 95'])
})

void test('AC-12: the same arrow once it ran owes nothing, as its lost lines are not counted', () => {
  const report = reportOfArrow('src/state/s.ts', 1).replace(/^DA:(\d),1$/gm, 'DA:$1,0')
  assert.deepEqual(
    judge(parseLcov(report), ['src/state/s.ts'], () => longArrow('long')),
    [],
  )
})

void test('AC-12: an arrow with a block keeps only its signature out, called or not', () => {
  const source = 'export const f = (\n  a: string,\n): string => {\n  return a\n}\n'
  assert.deepEqual([...erasedLines(source)].sort(), [1, 2, 3, 6])
})

void test('AC-12: an executed line beside a type still counts when no run reached it', () => {
  const source = 'export type D = string\nexport const e = () => 1\n'
  const report = lcov('src/data/t.ts', 'DA:1,0\nDA:2,0')
  assert.deepEqual(
    judge(parseLcov(report), ['src/data/t.ts'], () => source),
    ['src/data/t.ts has lines at 0.00, under 95'],
  )
})

void test('AC-12: the test script runs the per file floor after the tests', () => {
  const { scripts } = JSON.parse(readFileSync(join(packageRoot, 'package.json'), 'utf8')) as {
    scripts: { test: string }
  }
  assert.match(scripts.test, /--test-reporter=lcov/)
  assert.match(scripts.test, /&& tsx scripts\/coverage-floor\.ts /)
})

void test('AC-12: a function declaration that ran keeps its signature out, and one never called keeps it in', () => {
  const source = 'export function f(error: unknown): void {\n  report(error)\n}\n'
  assert.deepEqual([...erasedLines(source, new Map([[1, 2]]))].sort(), [1, 4])
  assert.deepEqual([...erasedLines(source, new Map([[1, 0]]))].sort(), [4])
})
