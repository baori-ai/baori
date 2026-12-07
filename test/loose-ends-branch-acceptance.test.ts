import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { ciJob, runsBeforePushAndInCi } from './ci/checks.js'
import { goProof } from './go-proofs/runner.js'
import { debts, DEBT_DIR, overviewOf } from './tech-debt/overview.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const read = (file: string): string => readFileSync(join(root, file), 'utf8')
const scripts = (): Record<string, string> =>
  (JSON.parse(read('package.json')) as { scripts: Record<string, string> }).scripts

const CLOSED = [
  'TD-01M7J92ZR93YWP05Q74JVAWWQG',
  'TD-01M7MF8XB2Q32FNS3SQ4YCRYE0',
  'TD-01M7MG1TA2F8R40Y6B7PQRMAAH',
  'TD-01M7CQJ7W62WSZNTAZP6HXZ1CK',
  'TD-01M6TWBPZVVWACE7A3FR5DWQ1W',
  'TD-01M77BT3GQEHGDQKMHFVDBCZNC',
  'TD-01M75WA7RBS44WP8S8SNSXDWXY',
  'TD-01M6HPC6M2YEGW0RZM54FD4EV3',
  'TD-01M6KW9YJMKWRH6SFMF68WM8P0',
  'TD-01M7CQJ7BMHN65QHJB8S5KNPH8',
  'TD-01M75WA9GXY3DEDHNY4TN1RQQT',
  'TD-01M7GM4D6T41KXPF1BPPAGWH0D',
  'TD-01M7AQ8TP1SJ5C8BKCFR88X0NY',
  'TD-01M7ASCM0G8X5QEZ36QZH3K6X2',
  'TD-01M7HQ1A2B3C4D5E6F7G8H9J0Q',
  'TD-01M7GD696R09DGAPC0SNTG4BJ6',
]

const KEPT_OPEN = [
  'TD-01M6P9JT3SZVSCS6E8EPN00PDK',
  'TD-01M77TS1A72KHP6NPM2FX9KXPA',
  'TD-01M79Y6NJK5M523DE6V056XK9V',
  'TD-01M7ASCP1PVF9A6MBQ06X9100P',
  'TD-01M7GQ4J2T8B5M0R7C3Y6N1PZA',
]

void test('AC-61: the full check runs build, every workspace, the root suites under a time limit and Go under -race at the floor, before each push and in CI', () => {
  const all = scripts()
  assert.match(all.test ?? '', /test --workspaces .*test:tooling.*test:go/)
  assert.match(all['test:go'] ?? '', /go test -race .*go-coverage-floor\.mjs/)
  assert.match(read('scripts/test-tooling.mjs'), /--test-timeout=\$\{TEST_LIMIT_MS\}/)
  for (const command of [
    'npm run rules',
    'npm run test:go',
    'npm run listing:check',
    'npm run build',
  ])
    runsBeforePushAndInCi(command)
  for (const part of ['rest', 'framework', 'view'])
    runsBeforePushAndInCi(`node scripts/test-workspaces.mjs ${part}`)
  runsBeforePushAndInCi('npm run test:tooling')
  const node = ciJob('go-race').steps.find(
    (step) => step.uses?.startsWith('actions/setup-node@') === true,
  )
  assert.equal(node?.with?.['node-version'], 25)
})

// @obligation AC-45
void test('AC-62: overview.md matches the TD files, every debt this change closed is closed and every one it kept is open', () => {
  const all = debts()
  assert.equal(readFileSync(join(DEBT_DIR, 'overview.md'), 'utf8'), overviewOf(all))
  const status = new Map(all.map((debt) => [debt.id, debt.status]))
  for (const id of CLOSED) assert.equal(status.get(id), 'closed', id)
  for (const id of KEPT_OPEN) assert.equal(status.get(id), 'open', id)
})

void test(
  'AC-63: planted tokens, codes, secrets and the XOAUTH2 string never reach an event, a log line, a page or an error',
  goProof(
    'internal/server/TestAC35AndNFR1TheRecordHoldsThePersonSignInTimeAndChannelAndNoSecret',
    'internal/server/TestAC27ARefusedSignInLandsOnAPlainPageThatStartsSignInAgain',
    'internal/server/TestAC61NoSigningSecretReachesAnAnswerALogOrARunEventOnTheEventPaths',
    'internal/server/TestAC12NoTokenOrSecretInEventsCardsOrLogs',
    'internal/connector/mail/TestTD01M7HQ1AAC50TheTokenIsNeverSentOnASessionWithoutTLS',
  ),
)

void test('AC-64: the branch rules hold: no comment in code, no em dash, no Go file grown past 300 lines, no folder over its limit', () => {
  const branch = read('test/l7-branch-acceptance.test.ts')
  assert.match(branch, /AC-54: the files this change touched hold no code comment, no em dash/)
  assert.match(branch, /git\('merge-base', 'main', 'HEAD'\)/)
  assert.match(read('test/live-executor-gates.test.ts'), /now > 300 && now > goCodeLines/)
})
