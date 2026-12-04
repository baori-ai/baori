import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

import { Icon } from '../src/components/player/Icon.js'
import { STATUS_CHIPS, statusWords } from '../src/state/search/run-history.js'

const VIEW = join(import.meta.dirname, '..')
const ROOT = join(VIEW, '..', '..')

const filesUnder = (dir: string): readonly string[] =>
  readdirSync(dir, { recursive: true, encoding: 'utf8' })
    .filter((name) => /\.tsx?$/.test(name))
    .map((name) => join(dir, name))

void test('AC-84: every status chip icon is hidden from screen readers while its word is read', () => {
  for (const status of STATUS_CHIPS.filter((one) => one !== '')) {
    const { word, icon } = statusWords(status)
    assert.match(renderToStaticMarkup(createElement(Icon, { name: icon })), /aria-hidden="true"/)
    assert.notEqual(word, status, `${status} shows its raw key`)
  }
})

/** The page tests this change added, which find parts of the page by role, label or data attribute only. */
const NEW_PAGE_TESTS = [
  'page-needs',
  'page-run-history',
  'page-controls',
  'page-controls-key',
  'page-learned',
  'page-policies',
  'page-source',
  'page-pane',
  'page-bao',
  'page-personality',
  'page-journey',
]

void test('AC-62: the new page tests never find a part by class, id, or first, last or nth', () => {
  for (const name of NEW_PAGE_TESTS) {
    const text = readFileSync(join(VIEW, 'test', `${name}.test.ts`), 'utf8')
    assert.doesNotMatch(text, /locator\(\s*['`]\s*[.#][\w-]/, `${name} finds a part by class or id`)
    assert.doesNotMatch(text, /\.(first|last|nth)\(/, `${name} picks by position`)
  }
})

void test('AC-77: every guard endpoint the view reads is one the guard already serves', () => {
  const served = execFileSync('git', ['ls-files', 'runtime'], {
    cwd: ROOT,
    encoding: 'utf8',
  })
    .split('\n')
    .filter((file) => file.endsWith('.go') && !file.endsWith('_test.go'))
    .map((file) => readFileSync(join(ROOT, file), 'utf8'))
    .join('\n')
  const read = new Set(
    filesUnder(join(VIEW, 'src', 'data'))
      .concat(filesUnder(join(VIEW, 'src', 'hooks')))
      .flatMap((file) => [...readFileSync(file, 'utf8').matchAll(/\/api\/[a-z][a-z/-]*[a-z]/g)])
      .map(([path]) => path),
  )
  assert.ok(read.size > 5, 'the view reads the guard')
  for (const path of read) assert.ok(served.includes(path), `${path} is not served by the guard`)
})

void test('AC-26: no rail file is left orphaned and Run history keeps the one run list', () => {
  const source = filesUnder(join(VIEW, 'src'))
  for (const file of readdirSync(join(VIEW, 'src', 'components', 'rail'))) {
    const name = file.replace(/\.tsx?$/, '')
    const users = source.filter((one) => readFileSync(one, 'utf8').includes(`/rail/${name}.js'`))
    assert.ok(users.length > 0, `${file} is imported by nothing`)
  }
  const runLists = source.filter((one) =>
    /<button[^>]*?data-run=\{row\.id\}/s.test(readFileSync(one, 'utf8')),
  )
  assert.deepEqual(
    runLists.map((one) => one.slice(VIEW.length + 1)),
    [join('src', 'components', 'runs', 'RunTable.tsx')],
  )
})

/**
 * The tests of today's story pieces (title card, credits, receipt, approval on stage, budget, untrusted, failure and
 * stop, presenter mode, story file save and the Technical switch), each with the assertions it held where this change
 * left main (d61c6849), so a test changed here may change its locators but never drop an assertion.
 */
const STORY_PIECE_ASSERTIONS: Readonly<Record<string, number>> = {
  'page-story': 27,
  'page-frames': 28,
  'page-credits': 30,
  'page-ending': 13,
  'story-receipt': 22,
  'page-approval-stage': 9,
  'page-budget': 7,
  'page-danger': 12,
  'page-presenter': 16,
  'page-story-file': 16,
  walk: 43,
}

const ASSERTION = /\bassert\.|\bexpect\(/g

void test('AC-61: the story piece tests keep every assertion they had before this change', () => {
  for (const [name, before] of Object.entries(STORY_PIECE_ASSERTIONS)) {
    const now = [...readFileSync(join(VIEW, 'test', `${name}.test.ts`), 'utf8').matchAll(ASSERTION)]
    assert.ok(
      now.length >= before,
      `${name} dropped assertions: ${String(before)} before, ${String(now.length)} now`,
    )
  }
})

const CLOCK =
  /\bclocked\(|\.clock\.(?:install|pauseAt|runFor|fastForward|setFixedTime)\(|clock: true/
/** A test that imports the story stage helpers, in a one-line or a wrapped import. */
const STAGE_IMPORT = /^(?:import [^\n]*|\}) from '\.\/story-page-support\.js'/m
const REDUCED = /reducedMotion: 'reduce'|emulateMotion\([^,]+, 'reduce'\)/

void test('AC-63: the stage and walk tests drive time by a fake clock or reduced motion, never by frames or sleeps', () => {
  const stageTests = readdirSync(join(VIEW, 'test'))
    .filter((name) => name.endsWith('.test.ts'))
    .filter((name) => STAGE_IMPORT.test(readFileSync(join(VIEW, 'test', name), 'utf8')))
  assert.ok(stageTests.length > 10, 'the stage tests are found')
  for (const name of stageTests) {
    const text = readFileSync(join(VIEW, 'test', name), 'utf8')
    assert.ok(CLOCK.test(text) || REDUCED.test(text), `${name} drives the story by the wall clock`)
    assert.doesNotMatch(text, /requestAnimationFrame|waitForTimeout/, `${name} waits on frames`)
  }
})
