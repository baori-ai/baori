import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { debts } from './tech-debt/overview.js'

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
  { doc: 'docs/drivers/azure.md', code: 'runtime/internal/drivers/azure/driver.go' },
  { doc: 'docs/drivers/gcp.md', code: 'runtime/internal/drivers/gcp/driver.go' },
  { doc: 'docs/drivers/digitalocean.md', code: 'runtime/internal/drivers/digitalocean/driver.go' },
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

/** One capability a cloud's driver code fixes, and the words its page must answer with. */
interface Stated {
  readonly question: (typeof questions)[number]
  readonly file: string
  readonly code: RegExp
  readonly page: RegExp
}

const REACH = questions[0]
const PAUSE = questions[1]
const CEILING = questions[3]
const WAKES = questions[5]
const SECRETS = questions[7]
const SCALING = questions[9]

/** The capabilities each later cloud's driver fixes in code, as its page states them. */
const stated: Readonly<Record<string, readonly Stated[]>> = {
  azure: [
    { question: REACH, file: 'database.go', code: /"Standard_B1ms"/u, page: /Standard_B1ms/u },
    { question: REACH, file: 'database.go', code: /serverVersion += "16"/u, page: /version 16/u },
    {
      question: REACH,
      file: 'database.go',
      code: /AllowAzureServices/u,
      page: /AllowAzureServices/u,
    },
    {
      question: PAUSE,
      file: 'access.go',
      code: /flexibleServers\/stop\/action/u,
      page: /`stop` and `start`/u,
    },
    {
      question: CEILING,
      file: 'schedule.go',
      code: /runTimeout += 30 \* time\.Minute/u,
      page: /30 minutes/u,
    },
    {
      question: WAKES,
      file: 'schedule.go',
      code: /"\*\/1 \* \* \* \*"/u,
      page: /\*\/1 \* \* \* \*/u,
    },
    { question: SCALING, file: 'compute.go', code: /maxLanes += 8\b/u, page: /at most 8/u },
    { question: SCALING, file: 'compute.go', code: /maxMemoryMB += 8192/u, page: /8192 MB/u },
  ],
  gcp: [
    { question: REACH, file: 'database.go', code: /"db-f1-micro"/u, page: /db-f1-micro/u },
    {
      question: REACH,
      file: 'database.go',
      code: /cloudsql\.iam_authentication/u,
      page: /cloudsql\.iam_authentication/u,
    },
    { question: PAUSE, file: 'database.go', code: /activationPolicy/u, page: /activationPolicy/u },
    { question: CEILING, file: 'compute.go', code: /requestTimeout += "3600s"/u, page: /3600s/u },
    {
      question: CEILING,
      file: 'jobs.go',
      code: /dueTimeout = 5 \* time\.Minute/u,
      page: /--time-left 5m0s/u,
    },
    {
      question: WAKES,
      file: '../jobrun/drive.go',
      code: /DueCadence *= "\* \* \* \* \*"/u,
      page: /\* \* \* \* \*/u,
    },
    {
      question: SCALING,
      file: 'compute.go',
      code: /defaultMaxLanes = 10\b/u,
      page: /starts at 10/u,
    },
    { question: SCALING, file: 'compute.go', code: /concurrency += 80\b/u, page: /is\s+80/u },
  ],
  digitalocean: [
    { question: REACH, file: 'database.go', code: /"db-s-1vcpu-1gb"/u, page: /db-s-1vcpu-1gb/u },
    {
      question: REACH,
      file: 'attach.go',
      code: /"PGSSLMODE", "verify-full"/u,
      page: /PGSSLMODE=verify-full/u,
    },
    {
      question: REACH,
      file: 'database.go',
      code: /firewallRule\{Type: kindApp/u,
      page: /rule type `app`/u,
    },
    {
      question: PAUSE,
      file: 'scale.go',
      code: /return drivers\.ErrNotSupported/u,
      page: /drivers\.ErrNotSupported/u,
    },
    { question: SECRETS, file: 'attach.go', code: /"type": "SECRET"/u, page: /type `SECRET`/u },
    { question: SCALING, file: 'attach.go', code: /"instance_count": 1\b/u, page: /exactly one/u },
  ],
}

// @obligation AC-2
void test('AC-2: the Azure, Google Cloud and DigitalOcean pages state the capabilities their driver code fixes', () => {
  for (const [cloud, facts] of Object.entries(stated)) {
    const page = readFileSync(join(root, `docs/drivers/${cloud}.md`), 'utf8')
    for (const { question, file, code, page: words } of facts) {
      const source = readFileSync(join(root, 'runtime/internal/drivers', cloud, file), 'utf8')
      assert.match(source, code, `${cloud}/${file} no longer holds what its page states`)
      assert.match(answerTo(page, question), words, `${cloud}.md, "${question}"`)
    }
  }
})

// @obligation AC-2
void test('AC-2: the compose proof debt and the filled pin debt are closed and name their proof', () => {
  const all = debts()
  const proofs: readonly (readonly [string, RegExp])[] = [
    ['TD-01M8M1X5ZA5GCV9B4FB7N3348Y', /TestComposeCallsBetweenAgentsWithEgretStopped.*e06d02c5/u],
    ['TD-01M8E6ZJKRWTQ2Y87CQ2532GWB', /deploy-pin\.mjs check.*bf88f352/u],
  ]
  for (const [id, proof] of proofs) {
    const debt = all.find((one) => one.id === id)
    assert.equal(debt?.status, 'closed', id)
    assert.match(debt.closedReason, proof, id)
  }
  const readme = readFileSync(join(root, 'runtime/cmd/deploy/README.md'), 'utf8')
  assert.doesNotMatch(readme, /ship empty/u)
  const pin = readFileSync(join(root, 'runtime/cmd/deploy/runtime-pin.json'), 'utf8')
  assert.match(pin, /@sha256:[0-9a-f]{64}/u)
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

/** The text of a page with each run of white space as one space. */
const pageOf = (name: string): string =>
  readFileSync(join(root, 'docs/drivers', `${name}.md`), 'utf8').replaceAll(/\s+/gu, ' ')

/** What the AWS page says of the resume on a run's own version and of its limits. */
const resumeFacts = [
  'goes on with the function version it started on',
  "invokes the run's own version once",
  "only when the run's store schema version is the one the store has now",
  '`version-unavailable`',
  'when the version is gone, or when a person pulled the release',
  'A run with no recorded version goes on on the live one',
  'no version is invoked',
] as const

void test("AC-107: AWS describes the resume on the run's own version and its limits, and the other four say only the plan is pinned", () => {
  const aws = pageOf('aws')
  for (const fact of resumeFacts) assert.ok(aws.includes(fact), fact)
  const debt = debts().find((one) => one.title.includes('only its plan is pinned'))
  assert.equal(debt?.status, 'open')
  for (const name of ['server', 'azure', 'gcp', 'digitalocean']) {
    const page = pageOf(name)
    assert.ok(page.includes('Only the plan is pinned.'), name)
    assert.ok(page.includes(debt.id), `${name} names the debt`)
    assert.ok(!page.includes('goes on with the function version'), name)
  }
})

/** What the live mode section of each page says of the place the setting has there. */
const livePlaces = {
  aws: 'Deploying a digest that is already published gives that version again, with its old settings.',
  azure: '`<environment>-due` job and its `<environment>-run` job',
  gcp: 'The due and run jobs copy the variables of the service at each deploy',
  digitalocean: 'an environment variable of the `agent` service',
  server: 'On this target there is no way to set it yet.',
} as const

void test('every deploy guide says an image serves on fakes until live mode is set, and where to set it', () => {
  for (const [name, place] of Object.entries(livePlaces)) {
    const said = answerTo(readFileSync(join(root, `docs/drivers/${name}.md`), 'utf8'), 'live mode')
    assert.match(said, /serves on fakes until `BAORI_GUARD_MODE=live` is set/u, name)
    assert.ok(said.replaceAll(/\s+/gu, ' ').includes(place), `${name} names the place`)
  }
  for (const page of ['runtime/cmd/deploy/README.md', 'docs/modules/framework/features/cli/api.md'])
    assert.match(
      readFileSync(join(root, page), 'utf8'),
      /serves on fakes until `BAORI_GUARD_MODE=live`/u,
      page,
    )
})
