import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')

/** The ten B28 capability questions, word for word from docs/design/remaining-build.md. */
const questions = [
  'database reach without standing network cost',
  'database pause and wake time',
  'front desk store',
  'invocation ceiling and streaming',
  'websockets',
  'one-time and repeating wakes',
  'queue',
  'secret store',
  'object store lifecycle',
  'account concurrency limits and reserved capacity',
] as const

/** Each driver doc and the code its doc must come before. */
const drivers = [
  { doc: 'docs/drivers/server.md', code: 'runtime/internal/drivers/server/driver.go' },
  { doc: 'docs/drivers/aws.md', code: 'runtime/internal/drivers/aws/driver' },
] as const

/** The text under a heading naming the question, up to the next heading, or nothing. */
function answerTo(text: string, question: string): string {
  const lines = text.split('\n')
  const at = lines.findIndex(
    (line) => /^#{2,4} /u.test(line) && line.toLowerCase().includes(question),
  )
  if (at < 0) return ''
  const next = lines.findIndex((line, index) => index > at && /^#{1,4} /u.test(line))
  return lines
    .slice(at + 1, next < 0 ? undefined : next)
    .join(' ')
    .trim()
}

/** The commit that first added a path, or nothing while it is not committed. */
function addedIn(path: string): string {
  const log = spawnSync('git', ['log', '--diff-filter=A', '--format=%H', '--reverse', '--', path], {
    cwd: root,
    encoding: 'utf8',
  })
  return log.stdout.split('\n')[0]?.trim() ?? ''
}

const before = (earlier: string, later: string): boolean =>
  earlier === later ||
  spawnSync('git', ['merge-base', '--is-ancestor', earlier, later], { cwd: root }).status === 0

// @obligation AC-51
void test('AC-51: every driver doc answers all ten B28 capability questions, and the doc commit precedes the driver code commit', () => {
  for (const { doc, code } of drivers) {
    assert.ok(existsSync(join(root, doc)), `${doc} is missing`)
    const text = readFileSync(join(root, doc), 'utf8')
    for (const question of questions) {
      assert.ok(
        answerTo(text, question).length > 40,
        `${doc} does not answer "${question}" under its own heading`,
      )
    }
    const docCommit = addedIn(doc)
    const codeCommit = addedIn(code)
    if (docCommit !== '' && codeCommit !== '') {
      assert.ok(before(docCommit, codeCommit), `${doc} was committed after ${code}`)
    }
  }
})

/** The real-AWS numbers the AWS driver doc must keep open, each with its layer 3 sandbox test. */
const awsOpenItems = [
  { number: 'cold start', test: 'TestSandboxColdStart' },
  { number: 'aurora serverless v2 resume', test: 'TestSandboxAuroraResume' },
  { number: 'concurrency', test: 'TestSandboxConcurrency' },
  { number: 'websocket limits', test: 'TestSandboxWebSocketLimits' },
  { number: 'lifecycle timing', test: 'TestSandboxLifecycleTiming' },
] as const

// @obligation AC-61
// @obligation AC-54
void test('AC-61 AC-54: aws open items: every real-AWS number is an open item naming its awssandbox test, and no emulator number reads as a real-AWS result', () => {
  const text = readFileSync(join(root, 'docs/drivers/aws.md'), 'utf8')
  const open = text.slice(text.indexOf('## Open items: real-AWS numbers'))
  assert.ok(open.length > 200, 'docs/drivers/aws.md has no open items section')
  assert.match(open, /^A1, A2, A3 and the `at\(\)` half of A7 are measured\./mu)
  const rows = open.split('\n').filter((line) => /^\| A\d+ /u.test(line))
  assert.ok(rows.length >= 8, `the open items table has ${String(rows.length)} rows`)
  for (const row of rows) {
    assert.match(row, /`TestSandbox\w+`/u, `${row} names no awssandbox test`)
    assert.match(
      row,
      /\d+(\.\d+)? (s|ms)\b|: \d+|owed|ready to measure/u,
      `${row} gives no measurement and no status`,
    )
  }
  const measured = readFileSync(
    join(root, 'runtime/internal/drivers/aws/sandbox/sandbox_test.go'),
    'utf8',
  )
  assert.match(measured, /^\/\/go:build awssandbox$/mu)
  const folder = join(root, 'runtime/internal/drivers/aws/sandbox')
  const suite = readdirSync(folder)
    .filter((file) => file.endsWith('_test.go'))
    .map((file) => readFileSync(join(folder, file), 'utf8'))
    .join('\n')
  for (const { number, test: name } of awsOpenItems) {
    const row = open.split('\n').find((line) => line.toLowerCase().includes(number))
    assert.ok(
      row?.includes(`\`${name}\``) === true,
      `the open item "${number}" does not name ${name}`,
    )
    assert.match(suite, new RegExp(`func ${name}\\(t \\*testing\\.T\\)`, 'u'))
  }
  assert.doesNotMatch(
    text.slice(0, text.indexOf('## Open items: real-AWS numbers')),
    /\b\d+(\.\d+)?\s?(ms|milliseconds)\b/u,
    'the doc reports a measured time outside the open items, where only real-AWS numbers belong',
  )
})
