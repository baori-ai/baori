import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const read = (path: string): string => readFileSync(join(root, path), 'utf8')

/** The one line of a page that opens with these words, without its list mark. */
function lineOf(page: string, opening: string): string {
  const found = page.split('\n').filter((line) => line.replace(/^- /u, '').startsWith(opening))
  assert.equal(found.length, 1, `the page has one line that opens with "${opening}"`)
  return found[0] ?? ''
}

void test('AC-20: the sync page says what becomes of a killed sync on each store', () => {
  const page = read('docs/modules/knowledge/features/sync/api.md')
  const durable = lineOf(page, '**A store that keeps its documents, in live mode**')
  assert.match(durable, /embedded or Postgres/u)
  assert.match(durable, /keeps checkpoints/u)
  assert.match(lineOf(page, '**Fakes** keep nothing'), /keeps no checkpoint/u)
  const left = lineOf(page, '**A live sync, and a guard on fakes starts first.**')
  assert.match(left, /leaves the sync as it is/u)
  assert.match(left, /shown as running until a guard in live mode finishes it/u)
  const taken = lineOf(page, '**A fakes sync, and a live guard starts first.**')
  assert.match(taken, /against the live sources and the live store/u)
  assert.match(taken, /waits for its vectors until the next sync/u)
  const older = lineOf(page, '**A sync an older Baori left**')
  assert.match(older, /ends the old one as failed/u)
  assert.match(older, /start it again in live mode/u)
})

void test('AC-42: the cli page says a test-key CI release has no locks and when the lock secret is asked for', () => {
  const page = read('docs/modules/framework/features/cli/api.md')
  const words = lineOf(page, '`baori release --ci` needs')
  assert.match(words, /A release signed with the test key has no locks/u)
  assert.match(words, /`locks: "none"`/u)
  const note = /reason[\s\S]*?const noReleaseLocks =\s*'([^']+)'/u
  const source = read('packages/baori/src/release/ci/ci-line.ts')
  const sentence = note.exec(source)?.[1] ?? 'no sentence in the source'
  assert.ok(words.includes(sentence), 'the page gives the sentence the command prints')
  assert.match(words, /needs the secret even if an outage follows/u)
})

/** The sentences the guard says of a local model, as its source writes them, with its blanks named as the docs do. */
function localSentences(): string[] {
  const client = read('runtime/internal/models/local/client.go')
  const served = read('runtime/internal/models/local/served.go').replace(/"\s*\+\n\s*"/gu, '')
  const unopened = /"(Nothing answers at )" \+ parsed\.Host \+ "([^"]+)"/u.exec(client)
  const formats = [...served.matchAll(/Sprintf\("(%s does not have %s[^"]+)"/gu)].map(
    (one) => one[1] ?? '',
  )
  const named = formats.map((format) =>
    ['<host>', '<id>', '<names>', ''].reduce((text, blank) => text.replace('%s', blank), format),
  )
  return [`${unopened?.[1] ?? ''}<host>${unopened?.[2] ?? ''}`, ...named]
}

void test('AC-74: the pages on the local model give each case in the words of the code', () => {
  const metadata = JSON.parse(read('packages/model-local/package.json')) as {
    baori: { test_key_help: string }
  }
  const said = [metadata.baori.test_key_help, ...localSentences()]
  assert.equal(said.length, 5)
  for (const page of [
    'packages/model-local/README.md',
    'docs/instructions/drivers/README.md',
    'docs/instructions/models/README.md',
  ])
    for (const sentence of said)
      assert.ok(read(page).includes(`\`${sentence}\``), `${page} does not say: ${sentence}`)
})

/** What the cli page says of an existing repository. */
const existingRepository = (): string => {
  const page = read('docs/modules/framework/features/cli/api.md')
  return page.split('### In an existing repository\n')[1]?.split('\n## ')[0] ?? ''
}

void test('AC-94: the cli page says what protects a session outside agents/ and what does not', () => {
  const words = existingRepository()
  for (const said of [
    /session at the top of the repository has none of the protection of the app settings/u,
    /only with the Baori plugin on and, in Codex, only after you approved its hooks/u,
    /Without it nothing can block saved cases/u,
    /The forms it knows are a short list kept by hand/u,
    /A script that opens files by itself is missed, and a miss leaves no record/u,
    /below `agents\/`\*\* gets one sentence from the session check[^.]*, and no refusal of the hook/u,
  ])
    assert.match(words, said)
})

void test('AC-147: until a dated try shows the hook in Codex, the docs count Codex as not protected at the top', () => {
  const record = read('docs/design/spike-s1-sandbox.md')
  const calls = [
    ...record.matchAll(/^\| Does the hook run before a \w+ call\? .*\| ([a-z ]+?) +\|$/gmu),
  ]
  assert.equal(calls.length, 3)
  const shown = calls.every((row) => row[1] === 'shown')
  assert.equal(existingRepository().includes('Codex counts as not protected at the top'), !shown)
  assert.equal(record.includes('are not met for Codex'), !shown)
})

const debtPath = 'docs/instructions/tech-debt/TD-01M902CGKFCJ0XMA6NC1S6YDK0.md'

/** The pages that say what the proof of a real case shows: the command, the log and the debt entry. */
function proofPages(): readonly string[] {
  const page = read('docs/modules/framework/features/cli/api.md')
  const log = read('docs/decisions-during-build.md')
  return [
    page.split('## `baori case:add <file>')[1]?.split('\n## ')[0] ?? '',
    log.split('### A real case needs the proof of the scrub hook')[1]?.split('\n### ')[0] ?? '',
    read(debtPath),
  ]
}

void test('AC-112: the pages say what the proof of a real case shows and what it does not', () => {
  for (const words of proofPages()) {
    for (const said of [
      /the hook read a message of this session in the last hour/u,
      /does not prove that messages sent before the hooks were approved were scanned/u,
      /can no longer save a real case from a plain terminal/u,
      /With no sandbox a command could forge a mark/u,
      /is matched with the mark and is no secret/u,
      /Shown by the tries of 1 January 2027/u,
      /Still open: /u,
    ])
      assert.match(words, said)
    assert.doesNotMatch(words, /protection is (?:now )?complete|fully protected|closes the gap/iu)
  }
  lineOf(read('docs/decisions-during-build.md'), '**`case:add` never guesses the host.**')
  const replaced = lineOf(proofPages()[1] ?? '', 'This replaces the older line')
  assert.match(replaced, /`case:add` never guesses the host\./u)
  assert.match(replaced, /`baori case:add` refuses every real case/u)
})

void test('AC-113: the Codex half of the debt entry is open until the try shows a stopped message and a saved case', () => {
  const record = read('docs/design/spike-s1-sandbox.md')
  const stopped = lineOf(record, '| Hooks approved: is the message stopped before the AI?')
  const debt = read(debtPath)
  const shown = stopped.split('|')[2]?.trim() === 'shown'
  assert.equal(shown, false, 'the try was made: close the Codex half and name Gemini only')
  assert.match(debt, /^status: "open"$/mu)
  assert.match(debt, /^title: "Codex and Gemini have no scrub hook/mu)
  assert.match(debt, /The Codex half[\s\S]*stays open until the record/u)
})

const rulingPages = [
  'docs/design/ai-first.md',
  'docs/requirements.md',
  'docs/instructions/benchmarks/README.md',
  'docs/progress.md',
]

/** The 2027-01-01 entry of this change in the decisions log. */
function entryOfChange(): string {
  const log = read('docs/decisions-during-build.md')
  return log.split('\n## 2027-01-01: the 20 open development issues')[1]?.split('\n## ')[0] ?? ''
}

/** A part of that entry, from its heading to the next of the same level. */
const partOf = (opening: string): string =>
  entryOfChange().split(`\n### ${opening}`)[1]?.split('\n### ')[0] ?? ''

void test('AC-116: the app folder is always agents/, and a long flow is counted in steps', () => {
  for (const path of rulingPages) {
    const page = read(path)
    assert.doesNotMatch(page, /any name allowed/iu, path)
    assert.doesNotMatch(page, /\b(?:fifteen|15) lines\b/iu, path)
  }
  assert.match(read('docs/design/ai-first.md'), /`baori\.config\.ts`, always named `agents\/`/u)
  for (const path of rulingPages.slice(1, 3))
    assert.match(read(path), /more than 15 main steps or more than 5 side by side/u, path)
  assert.match(read('docs/progress.md'), /A flow over 15 main steps warns/u)
  const code = read('packages/baori/src/compile/shape/long-flow.ts')
  assert.match(code, /maxEntries = 15\n[\s\S]*maxParallel = 5\n/u)
})

void test('AC-117: the server page says that one installation serves one business', () => {
  const page = read('docs/drivers/server.md').replace(/\s+/gu, ' ')
  assert.match(page, /One installation serves one business\./u)
  assert.match(page, /Two businesses need two installations/u)
})

void test('AC-118: the AWS page knows the pin is filled, and the design says where the settings of an existing repository sit', () => {
  const pin = read('runtime/cmd/deploy/runtime-pin.json')
  assert.match(pin, /@sha256:[0-9a-f]{64}"/u)
  const aws = read('docs/drivers/aws.md')
  assert.doesNotMatch(aws, /placeholder/iu)
  assert.match(aws, /`runtime-pin\.json` and `release-key\.pub` are filled/u)
  const settings = read('docs/design/ai-first.md')
    .split('\n')
    .find((line) => line.includes('for an existing repository (issue 195'))
  assert.match(settings ?? '', /`\.claude` and `\.codex` settings stand in the app folder/u)
  assert.match(settings ?? '', /only `\.paqad\/` at the top/u)
})

/** What the server page says of a try of the passkey page, on one line. */
const passkeySteps = (): string =>
  (read('docs/drivers/server.md').split('## Try the passkey page on your own machine\n')[1] ?? '')
    .split('\n## ')[0]
    ?.replace(/\s+/gu, ' ') ?? ''

/** The state of a test script in the log: its dated result, or that it is owed. A row of a later entry wins. */
function stateOf(script: string): string {
  const rows = partOf('The test scripts the issues ask to run again').split('\n')
  const found = rows.filter((row) => row.startsWith(`| ${script} `))
  assert.equal(found.length, 1, `the log has one row for ${script}`)
  const log = read('docs/decisions-during-build.md')
  const since = log.slice(log.indexOf(entryOfChange())).split('\n')
  const last = since.findLast((row) => row.startsWith(`| ${script} `))
  return last?.split('|')[3]?.trim() ?? ''
}

void test('AC-119: the passkey steps use localhost, ask for https on a real server and say that nobody has tried them', () => {
  const steps = passkeySteps()
  assert.match(steps, /BAORI_CONNECTOR_ORIGIN=http:\/\/localhost:8444 /u)
  assert.match(steps, /Open `http:\/\/localhost:8444\/_baori\/v1\/passkeys\/new`/u)
  assert.match(steps, /a real server needs https/u)
  const untried = stateOf('B-56-O').startsWith('Owed')
  assert.equal(steps.includes('No person has tried these steps yet.'), untried)
})

void test('AC-18: the server page says what was tried and how to remove a passkey', () => {
  const steps = passkeySteps()
  assert.match(steps, /\*\*The owner tried these steps on 2 January 2027\*\*/u)
  assert.match(
    steps,
    /Not shown by that try: [^.]*a cancel \(step 6\), a second device, and a real server/u,
  )
  assert.match(steps, /rm "<connector folder>\/passkeys\/<PERSON ID>\.json"/u)
  assert.match(steps, /docker run --rm -v <connector volume>:\/connector alpine rm /u)
  assert.match(steps, /The connector needs no restart\./u)
  assert.match(steps, /may be one that Go live cannot find/u)
  assert.match(steps, /Delete the newest passkey for this server on your device, wait a minute/u)
  for (const debt of ['TD-01MBAT8DAWKXGTVSDS2HDAKXHE', 'TD-01MBAT8E7W08RH9R7X92H0GTZ8'])
    assert.ok(steps.includes(debt), debt)
  const overview = read('docs/instructions/tech-debt/overview.md')
  assert.doesNotMatch(overview, /TD-01M902CJDTJEPEQWMS1ET48GYJ/u)
})

void test('AC-122: the passkey debt is closed only when the log says that the owner used the passkey', () => {
  const debt = read('docs/instructions/tech-debt/TD-01M902CJDTJEPEQWMS1ET48GYJ.md')
  const open = /^status: "open"$/mu.test(debt)
  assert.equal(open, stateOf('B-56-O').startsWith('Owed'))
  assert.match(debt, open ? /^closed_reason: null$/mu : /^closed_reason: ".+"$/mu)
})

void test('AC-123: the log holds the seven rulings with five reasons each, and marks what they replace', () => {
  const part = partOf('The seven rulings of 30 December 2026')
  const rulings = part.split(/^#### Ruling /mu).slice(1)
  assert.deepEqual(
    rulings.map((ruling) => ruling.slice(0, 2)),
    ['1:', '2:', '3:', '4:', '5:', '6:', '7:'],
  )
  for (const ruling of rulings)
    for (const point of [
      'Chosen',
      'As built',
      'Scalability',
      'Maintenance',
      'Cost',
      'Security',
      'Usability',
    ])
      assert.match(ruling, new RegExp(`^- \\*\\*${point}:\\*\\* \\S`, 'mu'), ruling.slice(0, 40))
  const log = read('docs/decisions-during-build.md')
  for (const [earlier, ruling] of [
    ['P3-14', 'ruling 7'],
    ['A-05', 'ruling 2'],
  ] as const) {
    const entry = log.split(`\n## 2026-12-04: ${earlier} `)[1]?.split('\n## ')[0] ?? ''
    assert.ok(entry.includes(`**Replaced on 1 January 2027** by ${ruling} of`), earlier)
  }
  assert.match(
    log,
    /^- The loop agent is a second agent of the lead follow-up example\.\n(?: {2}- _.*\n){5} {2}- \*\*Replaced on 1 January 2027\*\* \(issue 197\): the loop is in the Nightly report agent/mu,
  )
})

/** The scripts of the Docker test pass that the 20 issues ask to run again. */
const scripts =
  'B-02-H B-02-W B-05-O B-103-M B-103-W B-11-H B-115-C B-116-K B-12-R B-12-S B-122-H B-122-T B-162-H B-162-O B-188-H B-188-O B-189-H B-189-K B-189-O B-19-W B-190-H B-190-O B-191-H B-191-O B-193-H B-193-T B-197-H B-197-O B-24-H B-41-H B-56-O B-86-H B-86-T'

void test('AC-124: each script to run again has a dated result in the log or is owed', () => {
  for (const script of scripts.split(' '))
    assert.match(stateOf(script), /^(?:\d{1,2} \w+ 2027\b|Owed\b)/u, script)
  assert.match(stateOf('B-02-W'), /step 4 by hand: pass.*`baori create <parent>`/u)
  assert.match(stateOf('B-19-W'), /a flow of 16 main steps builds with one warning/u)
  assert.match(stateOf('B-12-R'), /step 1 is not applicable/u)
})

/** The earlier tests whose expected values changed: the file, its old title or the value it held, and the issue. */
const CHANGED_TESTS: readonly (readonly [string, string, number])[] = [
  ['control_test.go', 'TestFR36AReleaseOrCancelReachesTheNamedHeldRunsOrEveryOne', 183],
  ['selectors.test.ts', 'FR-34: the step counter counts settled steps of those seen', 182],
  ['docker-pass-doctor.test.ts', 'AC-203: on fakes the memory and knowledge rows', 189],
  ['page-run-facts.test.ts', 'AC-26: a run reads one UTC time and the same Started by', 174],
  ['run-search.test.ts', 'AC-26: a start time says UTC, also on a phone', 174],
  ['run-history.test.ts', 'AC-18: time choices map onto the guard search from filter', 174],
  ['run-choice.test.ts', 'AC-23 AC-25: a run choice reads in plain words', 174],
  ['case-hosts.test.ts', 'the codex host gets the sentence asking for a made-up case', 196],
  ['case-hosts.test.ts', 'case:add without --host refuses a real case with a sentence', 196],
  ['case-hosts.test.ts', 'passed `--host claude` alone', 196],
  ['egret-chain-e2e.test.ts', 'AC-38: through main() the hook blocks', 196],
  ['checks-shards.test.ts', 'expected 10 slices of tooling and 2 of the view', 122],
  ['workflow-guard.test.ts', 'AC-63: the release gate runs as parallel slices', 122],
  ['examples/lead-follow-up', 'AC-156: the lead list compiles to a tidy step and one loop', 197],
  ['examples/lead-follow-up', 'AC-156: the loop example builds and runs on fakes', 197],
]

void test('AC-137: the log names each earlier test that now expects something else, with its old title and the issue that is the reason', () => {
  const log = read('docs/decisions-during-build.md')
  const lines = log.slice(log.lastIndexOf('### Edits to earlier suites')).split('\n')
  for (const [file, was, issue] of CHANGED_TESTS) {
    const line = lines.find((one) => one.includes(file) && one.includes(was))
    assert.ok(line !== undefined, `${file}: ${was}`)
    assert.match(line, new RegExp(`issues? (?:\\d+ and )?${String(issue)}\\b`, 'u'), was)
  }
})

void test('AC-137: each test of a start time fixes the zone it reads it in', () => {
  const view = 'packages/view/test/'
  for (const name of ['run-times', 'run-choice', 'run-history'])
    assert.match(read(`${view}${name}.test.ts`), /\binZone\(/u, name)
  for (const name of ['page-run-facts', 'page-run-history'])
    assert.match(read(`${view}${name}.test.ts`), /\bzone: '[A-Z]\w+\/\w+'/u, name)
  assert.match(read(`${view}page-support.ts`), /timezoneId: PAGE_ZONE/u)
  assert.match(read(`${view}console-support.ts`), /timezoneId: options\.zone/u)
})
