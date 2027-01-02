// Baori asks for Node 26 or newer (issue 218, D-01MBAP9E7BCNTS2DQ8BGWCG7JT), and nothing of today still asks for the
// major before it. What names that one below is history or a measurement, and each of those places is named here.
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const read = (file: string): string => readFileSync(join(root, file), 'utf8')

const OLD = [
  '>=25([^0-9]|$)',
  'node-version: *.?25([^0-9]|$)',
  "node-version'\\], 25([^0-9]|$)",
  'node:25([^0-9]|$)',
  'floorMajor = 25',
  'Node(\\.js)? 25([^0-9]|$)',
]

const KEPT_TITLE = 'the title of an earlier test, which stays as it was written'
const EARLIER = 'the earlier words a test compares the file of today with'
const MEASURED = 'what was measured on that Node'

/** The places that may name the old floor: a file or a folder, what its line says, and why. */
const HISTORY: readonly (readonly [string, RegExp, string])[] = [
  ['docs/decisions-during-build.md', /./u, 'the log of what was decided and when'],
  ['docs/instructions/tech-debt/', /./u, 'dated debt records'],
  ['.paqad/decisions/', /./u, 'the decision packets'],
  ['.paqad/scripts/rules/baori/', /"node": ">=25"/u, 'made-up packages a rule script is tested on'],
  ['docs/progress.md', /^- AC-2003 Docker rerun on `node:25-bookworm`/u, 'a dated run'],
  ['packages/baori/api.md', /^- Other built-ins, measured on Node 25\.8\.1/u, MEASURED],
  ['packages/contract/test/coverage-exclusions.test.ts', /Node 25 counts the lines/u, MEASURED],
  ['test/sealing-acceptance.test.ts', /permission model/u, MEASURED],
  ['packages/baori/test/__fixtures__/scrub/s5-set.json', /Der Build lief/u, 'a made-up message'],
  ['packages/baori/test/make-connector.test.ts', /^void test\('AC-11: /u, KEPT_TITLE],
  ['test/hardening-sweep-2-delivery.test.ts', /^void test\('AC-44: /u, KEPT_TITLE],
  ['test/l7-branch-acceptance.test.ts', /^(?: {2}|void test\()'AC-(?:52|61): /u, KEPT_TITLE],
  ['test/memory-knowledge-conformance-acceptance.test.ts', /^void test\('AC-1: /u, KEPT_TITLE],
  ['test/mcp-follow-ups-docs.test.ts', /^ +(?:\['the private|'when no) Node 25/u, EARLIER],
  ['test/runtime-five-features-delivery.test.ts', /^void test\('AC-58: /u, KEPT_TITLE],
  ['test/support-triage-acceptance.test.ts', /was\.replace\(/u, EARLIER],
  ['test/workspace-tests-workflow.test.ts', /^void test\('AC-61: /u, KEPT_TITLE],
  ['test/node-floor.test.ts', /./u, 'this list'],
]

/** Every line of a tracked file that names the old floor, as git finds it in the working tree. */
function oldFloorLines(): { file: string; text: string }[] {
  const patterns = OLD.flatMap((one) => ['-e', one])
  const found = spawnSync('git', ['grep', '-I', '-z', '-n', '-E', ...patterns], {
    cwd: root,
    encoding: 'utf8',
    maxBuffer: 64 * 1024 * 1024,
  })
  assert.equal(found.status, 0, found.stderr)
  return found.stdout
    .split('\n')
    .filter((line) => line !== '')
    .map((line) => {
      const [file = '', , ...text] = line.split('\0')
      return { file, text: text.join('\0') }
    })
}

void test('AC-36: nothing but history names Node 25', () => {
  const used = new Set<string>()
  const left = oldFloorLines().filter(({ file, text }) => {
    const entry = HISTORY.find(([place, said]) => file.startsWith(place) && said.test(text))
    if (entry !== undefined) used.add(entry[0])
    return entry === undefined
  })
  assert.deepEqual(
    left.map(({ file, text }) => `${file}: ${text.trim().slice(0, 200)}`),
    [],
  )
  const unused = HISTORY.map(([place]) => place).filter((place) => !used.has(place))
  assert.deepEqual(unused, [], 'a place that no longer names it leaves the list')
})

void test('AC-37: the three Node images are one pinned Node 26', () => {
  const builder = read('docker/runtime/builder.Dockerfile')
  const stages = [...builder.matchAll(/^FROM (node:\S+)/gmu)].map((one) => one[1] ?? '')
  assert.equal(stages.length, 2)
  const walked = /'mirror\.gcr\.io\/library\/(node:[^']+)'/u.exec(
    read('scripts/clean-machine/container.mjs'),
  )?.[1]
  for (const image of stages) {
    assert.match(image, /^node:26-bookworm-slim@sha256:[0-9a-f]{64}$/u)
    assert.equal(image, walked)
  }
})
