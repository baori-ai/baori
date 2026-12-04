// @obligation AC-21
// @obligation AC-22
// @obligation AC-23
// @obligation AC-26
// @obligation AC-25
// CI runs once per commit, stops stale runs, holds read-only permissions and pins every action to a commit.
import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const folder = join(root, '.github/workflows')
const read = (file: string): string => readFileSync(join(folder, file), 'utf8')
const all = readdirSync(folder).filter((one) => one.endsWith('.yml'))
const CHECKS = ['checks.yml']

void test('AC-21: each check runs on pull requests and on pushes to main only, and a newer PR push cancels the older run', () => {
  for (const file of CHECKS) {
    const text = read(file)
    assert.match(text, /^on:\n {2}push:\n {4}branches: \[main\]\n {2}pull_request:\n/mu, file)
    assert.match(
      text,
      /^concurrency:\n {2}group: \$\{\{ github\.workflow \}\}-\$\{\{ github\.event\.pull_request\.number \|\| github\.ref \}\}\n {2}cancel-in-progress: \$\{\{ github\.event_name == 'pull_request' \}\}$/mu,
      file,
    )
  }
})

void test('AC-21: every workflow sets permissions and pins every action to a full commit', () => {
  for (const file of all) {
    const text = read(file)
    assert.match(text, /^permissions:$/mu, file)
    for (const [, action] of text.matchAll(/uses: (\S+)/gu))
      assert.match(action ?? '', /@[0-9a-f]{40}$/u, `${file} ${action ?? ''}`)
  }
})

void test('AC-22: Dependabot updates npm, Go modules and actions weekly and leaves the rule fixtures alone', () => {
  const config = readFileSync(join(root, '.github/dependabot.yml'), 'utf8')
  for (const ecosystem of ['npm', 'gomod', 'github-actions'])
    assert.match(config, new RegExp(`package-ecosystem: ${ecosystem}\\n`, 'u'))
  assert.match(config, /exclude-paths:\n\s+- \.paqad\/scripts\/rules\/\*\*\/__fixtures__\/\*\*/u)
})

void test('AC-23: the nightly AWS workflow names its payload files in a step, since job env cannot read runner', () => {
  const text = read('aws-sandbox-nightly.yml')
  assert.doesNotMatch(text, /\$\{\{ runner\./u)
  assert.match(text, /echo "BAORI_AWS_SANDBOX_PAYLOAD=\$RUNNER_TEMP\/payload\.json"/u)
})

void test('AC-26: the one Go race run gets MySQL as well as Postgres, so the MySQL statement tests still run', () => {
  const job =
    read('checks.yml')
      .split(/^ {2}go-race:$/mu)[1]
      ?.split(/^ {2}\w[\w-]*:$/mu)[0] ?? ''
  assert.match(job, /mysql:\n\s+image: mysql:8\.4/u)
  assert.match(job, /MYSQL_TEST_DSN: root:baori@tcp\(127\.0\.0\.1:3306\)\/baori/u)
  assert.match(job, /BAORI_STORE_POSTGRES_URL: postgres:\/\/baori:baori@127\.0\.0\.1:5432\/baori/u)
})

void test('AC-25: the static and fast jobs install the pinned Paqad before their checks run', () => {
  const pin = 'paqad-ai@$(node -p "require(\'./plugins/baori/paqad-pin.json\').version")'
  for (const stage of ['static', 'fast']) {
    const job =
      read('checks.yml')
        .split(new RegExp(`^ {2}${stage}:$`, 'mu'))[1]
        ?.split(/^ {2}\w[\w-]*:$/mu)[0] ?? ''
    const install = job.indexOf(pin)
    assert.ok(
      install > 0 && install < job.indexOf(`node scripts/checks.mjs --stage ${stage}`),
      stage,
    )
    assert.match(job, /npm install -g --ignore-scripts/u)
  }
})
