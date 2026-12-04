import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { bannerOf } from '../packages/baori/src/cli/dev/banner.js'
import { shellQuote } from '../packages/baori/src/cli/dev/shell-quote.js'
import { shellWords } from './tooling/printed-command.js'

const banner = bannerOf({
  agents: [{ name: 'refund', module: 'support' }],
  guardUrl: 'http://127.0.0.1:4000',
  start: { agent: 'refund', sample: { note: "it's torn" } },
  entries: { entries: 1, routes: [] },
  approver: "o'neil",
})

const curlLines = banner
  .split('\n')
  .map((line) => line.trim())
  .filter((line) => line.startsWith('curl '))

void test('the printed curl commands split into the words sh gives them, quotes and all', () => {
  assert.equal(curlLines.length, 2)
  const [start = [], answer = []] = curlLines.map(shellWords)
  assert.deepEqual(start.slice(0, 5), [
    'curl',
    '-sS',
    '-X',
    'POST',
    'http://127.0.0.1:4000/api/runs',
  ])
  assert.ok(start.includes('content-type: application/json'))
  assert.deepEqual(JSON.parse(String(start.at(-1))), {
    agent: 'refund',
    input: { note: "it's torn" },
  })
  assert.match(String(answer.at(-1)), /"by":"o'neil"/u)
  assert.deepEqual(shellWords(shellQuote("a b'c")), ["a b'c"])
  assert.deepEqual(shellWords("curl 'http://h/api?x=1' '*'"), ['curl', 'http://h/api?x=1', '*'])
})

void test('a printed command that only works through a shell is refused, never run', () => {
  for (const command of [
    'curl $URL',
    'curl a; rm -rf x',
    'curl "a"',
    'curl `id`',
    'curl a | sh',
    'curl http://h/api?x=1',
    'curl http://h/*',
    'curl http://h/[ab]',
    'curl http://h/{a,b}',
    'curl ~/file',
    'curl a #note',
  ])
    assert.throws(() => shellWords(command), /more than bare and single-quoted words/u)
})

void test('the dev harness runs a printed command with no shell between', () => {
  for (const file of ['./cli-harness.ts', './tooling/printed-command.ts'])
    assert.doesNotMatch(readFileSync(new URL(file, import.meta.url), 'utf8'), /'sh', \['-c'/u)
  const printed = readFileSync(new URL('./tooling/printed-command.ts', import.meta.url), 'utf8')
  assert.match(printed, /execFileSync\('curl', args/u)
})
