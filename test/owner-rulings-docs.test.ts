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
  const older = lineOf(
    read('docs/decisions-during-build.md'),
    '**`case:add` never guesses the host.**',
  )
  assert.match(older, /Replaced on 1 January 2027 by issue 196/u)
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
