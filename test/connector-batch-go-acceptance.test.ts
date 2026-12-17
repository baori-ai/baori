import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkNamed, ciJob, ciJobsRunning } from './ci/checks.js'
import { repo } from './cli-harness.js'
import { goProof, optInProof } from './go-proofs/runner.js'

const connector = (name: string): string => `internal/connector/${name}`
const statements = (name: string): string => `internal/connector/statements/${name}`
const engine = (name: string): string => `internal/engine/${name}`
const fence = (name: string): string => `internal/connections/${name}`

const realServer = [
  'TestAC42AReadStatementThatInsertsIsRefusedByTheRealDatabaseWith25006',
  'TestAC43AnInjectionStringInATextParameterIsStoredAndComparedAsData',
  'TestAC44ARealResultPastItsRowOrByteLimitIsRefusedWhole',
]

void test(
  'AC-11: a Workspace read rate limited by 403 is retried with backoff, and a write answered 429 is not',
  goProof(
    connector('vendorwire/TestAC11OnlyGooglesRateLimitReasonsMakeA403ALimit'),
    connector('TestAC11AReadRateLimitedBy403IsRetriedWithBackoff'),
    connector('TestAC11ASendAnswered429AndAWriteRateLimitedBy403AreNotRetried'),
  ),
)

void test(
  'AC-18: a GitHub comment or issue waits for its bound approval, is sent once, and a changed one is not sent',
  goProof(
    engine('TestAC18AWriteWithNoApprovalSendsNothingToTheFixture'),
    engine('TestAC18ACommentOrIssueWaitsForItsBoundApprovalWhateverTheIssueSaysAndIsSentOnce'),
    engine('TestAC18ACommentOrIssueChangedAfterItsApprovalIsNotSent'),
  ),
)

void test(
  'AC-34: a mail connection dials only its declared host and ports, never a private, loopback or rebound address',
  goProof(
    fence('TestAC34AMailConnectionDialsOnlyItsDeclaredHostAndPortsWithTLSComplete'),
    fence('TestAC34APrivateLoopbackOrRebindingAnswerNeverReachesTheMailServer'),
  ),
)

void test(
  'AC-35: an IMAP literal over the largest answer is refused',
  goProof(connector('mail/TestAC35AnIMAPLiteralOverTheLargestAnswerIsRefused')),
)

void test(
  'AC-42: a read statement that inserts is refused with the named 25006 refusal and changes no row',
  optInProof(
    statements('TestAC42SQLSTATE25006IsTheNamedMislabelledStatementRefusal'),
    statements('TestAC42AReadStatementThatInsertsIsRefusedByTheRealDatabaseWith25006'),
  ),
)

void test(
  'AC-43: an injection string in a text parameter is kept as data, and a wrongly typed value is refused before any query',
  optInProof(
    statements('TestAC43AValueOfTheWrongDeclaredTypeIsRefusedBeforeAnyQuery'),
    statements('TestAC43AnInjectionStringInATextParameterIsStoredAndComparedAsData'),
  ),
)

void test(
  'AC-44: exactly maxRows rows answer, and one more row or a row wider than maxBytes is refused whole',
  optInProof(
    statements('TestAC44ExactlyMaxRowsAnswersAndOneMoreRowOrAWideRowIsRefusedWhole'),
    statements('TestAC44ColumnValuesAreDecodedAsJSONHoldsThem'),
    statements('TestAC44ARealResultPastItsRowOrByteLimitIsRefusedWhole'),
  ),
)

void test(
  'AC-45: a read runs READ ONLY with SET LOCAL limits, bound values and a rollback, and a write commits alone',
  goProof(
    statements(
      'TestAC45AReadIssuesBeginReadOnlyAndSetLocalLimitsBeforeItsQueryBindsItsValuesAndAlwaysRollsBack',
    ),
    statements('TestAC45AWriteCommitsInItsOwnTransactionAndRollsBackOnAnError'),
    statements('TestAC45AStatementPastItsTimeLimitIsStoppedAndStated'),
    statements('TestAC45AStatementIsRefusedWithoutItsConnectionUrlOrStatement'),
    statements('TestAC45AWriteThatReturnsRowsAndEveryRefusalBeforeCommitRollBack'),
  ),
)

void test(
  'AC-46: a result carrying a column the statement does not declare is refused',
  goProof(statements('TestAC46AResultCarryingAnUndeclaredColumnIsRefused')),
)

void test(
  'AC-47: a write statement runs only after its bound approval, once, and not with changed parameters',
  goProof(
    engine('TestAC47AWriteStatementWithNoApprovalOrChangedParametersRunsNothing'),
    engine('TestAC47AWriteStatementRunsOnlyAfterItsBoundApprovalWhateverTheRowSaysAndOnce'),
  ),
)

void test(
  'AC-48: an approved write whose commit answer is lost is unknown, parked and not run again',
  goProof(
    statements('TestAC48AWriteWhoseCommitAnswerIsLostIsUnknownAndNotStated'),
    engine('TestAC48AnApprovedWriteWhoseCommitAnswerIsLostIsParkedAndNotRunAgain'),
  ),
)

void test(
  'AC-50: a Postgres connection dials only its declared host and port, and every other connection keeps loopback refused',
  goProof(
    fence('TestAC50APostgresConnectionDialsItsDeclaredPrivateOrLocalHostAndPortOnly'),
    fence('TestAC50AnUndeclaredPortHostOrConnectionIsRefusedBeforeAnyDial'),
    fence('TestAC50AnyOtherConnectionNamingLoopbackIsStillRefused'),
    statements('TestAC50TheDriverDialsOnlyThroughTheFenceToTheDeclaredHostAndPort'),
  ),
)

interface GoEvent {
  Action?: string
  Test?: string
}

const offlineOutcomes = (): Promise<Map<string, string>> =>
  new Promise((resolve) => {
    const env = { ...process.env }
    Reflect.deleteProperty(env, 'BAORI_STORE_POSTGRES_URL')
    const args = ['test', '-count=1', '-json', '-run', `^(${realServer.join('|')})$`]
    const options = { cwd: join(repo, 'runtime'), env, maxBuffer: 2 ** 26 }
    execFile('go', [...args, './internal/connector/statements'], options, (_error, stdout) => {
      const found = new Map<string, string>()
      for (const line of stdout.split('\n').filter((one) => one.startsWith('{'))) {
        const event = JSON.parse(line) as GoEvent
        if (event.Test !== undefined && ['pass', 'fail', 'skip'].includes(event.Action ?? ''))
          found.set(event.Test, event.Action ?? '')
      }
      resolve(found)
    })
  })

void test('AC-53: with no database address the real-Postgres proofs report skipped, never passed', async () => {
  const found = await offlineOutcomes()
  for (const name of realServer) assert.equal(found.get(name), 'skip', name)
})

void test('AC-53: the store-postgres CI job runs the statements proofs against its server', () => {
  const job = ciJob('go-race')
  assert.equal(job.services?.postgres?.image, 'mirror.gcr.io/pgvector/pgvector:pg17')
  assert.match(job.env?.BAORI_STORE_POSTGRES_URL ?? '', /^postgres:\/\/[^@]+@127\.0\.0\.1:5432\//u)
  assert.deepEqual(ciJobsRunning('go-race'), ['go-race'])
  assert.equal(checkNamed('go-race').run, 'npm run test:go')
  const scripts = (
    JSON.parse(readFileSync(join(repo, 'package.json'), 'utf8')) as {
      scripts: Record<string, string>
    }
  ).scripts
  assert.match(scripts['test:go'] ?? '', /^cd runtime && .*go test -race .*\.\/\.\.\. /u)
})
