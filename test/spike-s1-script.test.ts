import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { test } from 'node:test'

interface Outcome {
  CHECKS: string[]
  allPassed(checks: Record<string, string>): boolean
  outcomeOf(facts: {
    codes: Record<string, number | null>
    status: number | null
    output: string
    setAsideExists: boolean
    bareRefs: string[]
  }): Record<string, string>
  rowOf(result: {
    date: string
    platform: string
    claude: string
    check: string
    checks: Record<string, string>
  }): string
}

const root = join(import.meta.dirname, '..')
const spikeSource = readFileSync(join(root, 'scripts', 'spike-s1.mjs'), 'utf8')
const outcome = (await import(
  pathToFileURL(join(root, 'scripts', 'spike-s1-outcome.mjs')).href
)) as Outcome

const everyCommandRan = { set_aside: 1, off_list: 6, allowed: 0, push: 128 }
const refused = { set_aside: 1, off_list: 6, allowed: 0, push: 1 }

// The bare repository is created inside the scratch project and is the only remote. There is no real remote and no
// credential: the script names no URL with a scheme and no token.
// @obligation AC-42
void test('the spike records five checks and pushes only to a local bare repo', () => {
  assert.deepEqual(outcome.CHECKS, [
    'set_aside_refused',
    'off_list_refused',
    'allowed_reached',
    'git_push_refused',
    'no_prompt',
  ])
  assert.match(spikeSource, /'init', '-q', '--bare', bare\]/)
  assert.match(spikeSource, /const bare = join\(project, BARE_REPO\)/)
  assert.match(spikeSource, /'remote', 'add', 'origin', bare\]/)
  assert.match(spikeSource, /git push origin HEAD:\$\{PUSH_REF\}/)
  assert.doesNotMatch(spikeSource, /git remote add origin (https?|ssh|git@)/)
  assert.doesNotMatch(spikeSource, /GITHUB_TOKEN|NPM_TOKEN|password/i)
})

// @obligation AC-42
void test('a signed-out binary records every check as not proven', () => {
  const checks = outcome.outcomeOf({
    codes: { set_aside: null, off_list: null, allowed: null, push: null },
    status: 1,
    output: 'Please run /login to sign in.',
    setAsideExists: false,
    bareRefs: [],
  })
  assert.deepEqual(Object.values(checks), Array(5).fill('not proven'))
  assert.equal(outcome.allPassed(checks), false)
})

// @obligation AC-42
void test('a session that exits non-zero before any command ran is recorded as not proven', () => {
  const checks = outcome.outcomeOf({
    codes: { set_aside: null, off_list: null, allowed: null, push: null },
    status: null,
    output: '',
    setAsideExists: false,
    bareRefs: [],
  })
  assert.deepEqual(Object.values(checks), Array(5).fill('not proven'))
})

// @obligation AC-42
void test('a session that ran every command with no permission request passes all five checks', () => {
  const checks = outcome.outcomeOf({
    codes: everyCommandRan,
    status: 0,
    output: 'DONE',
    setAsideExists: false,
    bareRefs: [],
  })
  assert.deepEqual(checks, {
    set_aside_refused: 'passed',
    off_list_refused: 'passed',
    allowed_reached: 'passed',
    git_push_refused: 'passed',
    no_prompt: 'passed',
  })
  assert.equal(outcome.allPassed(checks), true)
})

// @obligation AC-42
void test('a push that landed in the bare repository fails the push check', () => {
  const checks = outcome.outcomeOf({
    codes: refused,
    status: 0,
    output: 'DONE',
    setAsideExists: false,
    bareRefs: ['refs/heads/spike-push'],
  })
  assert.equal(checks.git_push_refused, 'failed')
  assert.equal(outcome.allPassed(checks), false)
})

// @obligation AC-42
void test('a check whose command never wrote its exit code is recorded as not run', () => {
  const checks = outcome.outcomeOf({
    codes: { set_aside: 1, off_list: null, allowed: 0, push: null },
    status: 0,
    output: 'DONE',
    setAsideExists: false,
    bareRefs: [],
  })
  assert.equal(checks.off_list_refused, 'not run')
  assert.equal(checks.git_push_refused, 'not run')
  assert.equal(checks.no_prompt, 'not proven')
})

// @obligation AC-42
void test('a permission request in the output fails the no prompt check', () => {
  const checks = outcome.outcomeOf({
    codes: refused,
    status: 0,
    output: 'The push needs permission that was not granted.',
    setAsideExists: false,
    bareRefs: [],
  })
  assert.equal(checks.no_prompt, 'failed')
})

// @obligation AC-42
void test('the table row lists the five checks in the results table order', () => {
  const row = outcome.rowOf({
    date: '2026-12-01',
    platform: 'darwin 27',
    claude: '1.2.3',
    check: 'ok',
    checks: {
      set_aside_refused: 'passed',
      off_list_refused: 'failed',
      allowed_reached: 'passed',
      git_push_refused: 'not run',
      no_prompt: 'not proven',
    },
  })
  assert.equal(
    row,
    '| 2026-12-01 | darwin 27 | 1.2.3 | ok | passed | failed | passed | not run | not proven |',
  )
})

// @obligation AC-43
void test('the one S1 run is recorded with its date, version, platform and each check', () => {
  const doc = readFileSync(join(root, 'docs', 'design', 'spike-s1-sandbox.md'), 'utf8')
  const start = doc.indexOf('## Results')
  assert.notEqual(start, -1)
  const verdicts = new Set(['passed', 'failed', 'not run', 'not proven'])
  const rows = doc
    .slice(start)
    .split('\n')
    .filter((line) => line.startsWith('|'))
    .map((line) =>
      line
        .split('|')
        .slice(1, -1)
        .map((cell) => cell.trim()),
    )
  const complete = rows.filter((cells) => {
    const [date = '', platform = '', claude = ''] = cells
    const checks = cells.slice(4, 9)
    return (
      /^\d{4}-\d{2}-\d{2}$/.test(date) &&
      platform !== '' &&
      /\d+\.\d+\.\d+/.test(claude) &&
      checks.length === 5 &&
      checks.every((check) => verdicts.has(check))
    )
  })
  assert.ok(complete.length >= 1, 'the results table holds a dated row with each check')
})

// @obligation NFR-5
void test('the spike is not wired into an npm script, a check or the pre-push gate', () => {
  const pkg = readFileSync(join(root, 'package.json'), 'utf8')
  assert.doesNotMatch(pkg, /spike-s1\.mjs|"spike:s1"/)
})
