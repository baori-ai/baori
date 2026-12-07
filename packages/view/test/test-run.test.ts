import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

import { coverageUnread, forReporter } from '../scripts/run-tests.js'
import { packageRoot } from './bundle-support.js'

const scratch = mkdtempSync(join(tmpdir(), 'baori-view-tap-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

const manifest = JSON.parse(readFileSync(join(packageRoot, 'package.json'), 'utf8')) as {
  scripts: { test: string }
}

/** One part of the view's real test script, under the NODE_OPTIONS the root's test:tap sets. */
const underTap = (part: string): ReturnType<typeof spawnSync> => {
  return spawnSync('sh', ['-c', part], {
    cwd: packageRoot,
    encoding: 'utf8',
    env: {
      ...process.env,
      NODE_TEST_CONTEXT: undefined,
      NODE_V8_COVERAGE: undefined,
      NODE_OPTIONS: '--test-reporter=tap',
      PATH: `${join(packageRoot, '../../node_modules/.bin')}:${process.env.PATH ?? ''}`,
    },
  })
}

const [runPart = '', floorPart = ''] = manifest.scripts.test.split(' && ')

void test('AC-12: under the TAP NODE_OPTIONS the real script prints TAP and writes the lcov', () => {
  const lcov = join(scratch, 'run.lcov')
  const one = join(scratch, 'one.test.ts')
  const answer = join(packageRoot, 'src/state/answer.js')
  writeFileSync(
    one,
    `import { test } from 'node:test'\nimport ${JSON.stringify(answer)}\ntest('one', () => {})\n`,
  )
  const part = runPart
    .replace(/test\/\*\.test\.ts( test\/\*\.test\.tsx)?/, one)
    .replace('coverage.lcov', lcov)
    .replace(/ --test-coverage-(lines|branches|functions)=95/g, '')
  const { status, stdout, stderr } = underTap(part)
  assert.equal(status, 0, String(stderr))
  assert.match(String(stdout), /^TAP version 13$/m)
  assert.match(String(stdout), /^# pass 1$/m)
  assert.doesNotMatch(String(stdout), /✔|▶/, 'a second reporter wrote into the TAP')
  assert.match(readFileSync(lcov, 'utf8'), /^SF:src\/state\/answer\.ts$/m)
})

void test('AC-12: under the TAP NODE_OPTIONS the per file floor still fails a file no test loaded', () => {
  const lcov = join(scratch, 'low.lcov')
  writeFileSync(lcov, 'SF:src/state/gone.ts\nend_of_record\n')
  const { status, stderr } = underTap(floorPart.replace('coverage.lcov', lcov))
  assert.equal(status, 1)
  assert.match(String(stderr), /src\/state\/answer\.ts is left untested: no test loaded it/)
})

void test('AC-12: the screen reporter gives way to the one NODE_OPTIONS names, and only then', () => {
  const args = ['--test-reporter=spec', '--test-reporter=lcov']
  assert.deepEqual(forReporter(args, '--test-reporter=tap --max-old-space-size=99'), {
    args: ['--test-reporter=tap', '--test-reporter=lcov'],
    nodeOptions: '--max-old-space-size=99',
  })
  assert.deepEqual(forReporter(args, '--test-reporter dot --test-reporter-destination=x'), {
    args: ['--test-reporter=dot', '--test-reporter=lcov'],
    nodeOptions: '',
  })
  assert.deepEqual(forReporter(args, '--max-old-space-size=99'), {
    args,
    nodeOptions: '--max-old-space-size=99',
  })
})

void test('a run whose only fault is a half written coverage file runs again, and no other run does', () => {
  const unread =
    'ℹ Warning: Could not report code coverage. SyntaxError: Unexpected end of JSON input'
  assert.equal(coverageUnread(1, `${unread}\nℹ fail 0\n`), true)
  assert.equal(coverageUnread(1, `# Warning: Could not report code coverage.\n# fail 0\n`), true)
  assert.equal(
    coverageUnread(1, `${unread}\nℹ fail 2\n`),
    false,
    'a failing test is never run again',
  )
  assert.equal(
    coverageUnread(1, 'ℹ fail 0\nlines 94.1 below 95\n'),
    false,
    'a low floor is never run again',
  )
  assert.equal(coverageUnread(0, `${unread}\nℹ fail 0\n`), false)
})
