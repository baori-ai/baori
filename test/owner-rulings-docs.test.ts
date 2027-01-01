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
