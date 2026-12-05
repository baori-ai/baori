import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { forBrowser } from '../scripts/run-tests.js'
import { restatesAction } from './e4/e4-browser.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

// @obligation AC-36
void test('AC-36: the high-risk prompt restates the exact bound action, screenshot', async () => {
  await restatesAction(browser)
})

const view = join(import.meta.dirname, '..')
const FIREFOX = join(view, 'test', 'e4-stepup-firefox.test.ts')
const workflows = join(view, '..', '..', '.github', 'workflows')

/** The Firefox cases live outside the default test/*.test.ts glob and run only by their own script, never skipped. */
// @obligation AC-1503
void test('AC-1503: the step-up proofs run on Firefox by the test:firefox script, from their own file', () => {
  assert.ok(existsSync(FIREFOX), 'test/e4-stepup-firefox.test.ts is missing')
  assert.match(readFileSync(FIREFOX, 'utf8'), /AC-1503/u)
  const manifest = JSON.parse(readFileSync(join(view, 'package.json'), 'utf8')) as {
    scripts: Record<string, string>
  }
  assert.match(manifest.scripts['test:firefox'] ?? '', /--firefox .*test\/\*-firefox\.test\.ts/u)
  assert.doesNotMatch(manifest.scripts.test ?? '', /firefox/u)
  const files = ['test/a.test.ts', 'test/e4-stepup-firefox.test.ts']
  assert.deepEqual(forBrowser(['--test', ...files]), ['--test', 'test/a.test.ts'])
  assert.deepEqual(forBrowser(['--firefox', '--test', ...files]), [
    '--test',
    'test/e4-stepup-firefox.test.ts',
  ])
})

// @obligation AC-1504
void test('AC-1504: CI installs firefox beside chromium and webkit and runs the Firefox cases', () => {
  const text = readFileSync(join(workflows, 'checks.yml'), 'utf8')
  const view = text.slice(text.indexOf('\n  view:\n'), text.indexOf('\n  go-race:\n'))
  const line = view.split('\n').find((one) => one.includes('npx playwright install'))
  assert.match(line ?? '', /chromium/u, 'the view job must install chromium')
  assert.match(line ?? '', /webkit/u, 'the view job must install webkit')
  assert.match(line ?? '', /firefox/u, 'the view job must install firefox')
  assert.match(
    view,
    /npm run test:firefox -w @baori\/view/u,
    'the view job must run the Firefox cases',
  )
})

/** Each step-up body that runs axe, from its export to the next one. */
const axeBodies = (): string[] =>
  readFileSync(join(view, 'test', 'e4', 'e4-browser.ts'), 'utf8')
    .split(/^export const /mu)
    .filter((body) => body.includes('axeViolations('))

// @obligation AC-1503
void test('AC-1503: no step-up body that runs axe first finds a dialog by role and name, which crashes the Firefox page on Linux', () => {
  const bodies = axeBodies()
  assert.ok(bodies.length >= 2)
  for (const body of bodies)
    assert.doesNotMatch(body, /getByRole\('(alert)?dialog', \{ name/u, body.slice(0, 40))
})
