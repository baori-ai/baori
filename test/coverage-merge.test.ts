// @obligation AC-145
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import {
  appendFileSync,
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  realpathSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { delimiter, join } from 'node:path'
import { after, before, test } from 'node:test'
import { pathToFileURL } from 'node:url'

const root = join(import.meta.dirname, '..')
const load = (path: string): Promise<unknown> => import(new URL(path, import.meta.url).href)

interface File {
  readonly name: string
}
interface Shard {
  readonly index: number
  readonly total: number
}
const { readRaw, writeSlice } = (await load('../scripts/coverage/raw.mjs')) as {
  readRaw: (folder: string, workspace: string) => { files: File[]; broken: string[] }
  writeSlice: (folder: string, shard: Shard, files: readonly File[]) => void
}
const { filesOf, judgeFiles } = (await load('../scripts/coverage-merge.mjs')) as {
  filesOf: (from: string, suite: string, total: number) => File[]
  judgeFiles: (workspace: string, files: readonly File[]) => number
}

delete process.env.NODE_TEST_CONTEXT
const scratch = realpathSync(mkdtempSync(join(tmpdir(), 'baori-coverage-merge-')))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

const SCRIPT =
  "tsx --test --experimental-test-coverage --test-coverage-lines=95 --test-coverage-branches=95 --test-coverage-functions=95 --test-coverage-include='src/**' --test-reporter=spec --test-reporter-destination=stdout --test-reporter=lcov --test-reporter-destination=coverage.lcov test/*.test.ts"

/** The size a source text is read by: three branches and a helper, so each test file covers a part of it. */
const SIZE = `const upper = (text: string): string => text.toUpperCase()

export function size(value: number, named?: { name: string }): string {
  if (value > 100) {
    return upper('large')
  }
  if (value < 0) {
    return 'none'
  }
  return named === undefined ? 'small' : upper(named.name)
}
`
const LOW = `export function low(value: number): string {
  if (value === 1) {
    return 'one'
  }
  if (value === 2) {
    return 'two'
  }
  if (value === 3) {
    return 'three'
  }
  return 'many'
}
export const never = (): string => 'never'
`
const asks = (from: string, call: string, answer: string): string =>
  `import assert from 'node:assert/strict'\nimport { test } from 'node:test'\nimport { ${call.split('(')[0] ?? ''} } from '../src/${from}.js'\ntest('${from} ${answer}', () => { assert.equal(${call}, '${answer}') })\n`

const TESTS = {
  'large.test.ts': asks('size', 'size(101)', 'LARGE'),
  'none.test.ts': asks('size', 'size(-1)', 'none'),
  'small.test.ts': asks('size', 'size(1)', 'small'),
  'named.test.ts': asks('size', "size(1, { name: 'x' })", 'X'),
}

interface Whole {
  readonly workspace: string
  readonly status: number | null
  readonly files: File[]
  readonly counts: string[]
}

/** Every count Node wrote, per file: lines, branches and functions, found and covered. */
const countsIn = (workspace: string): string[] =>
  readFileSync(join(workspace, 'coverage.lcov'), 'utf8')
    .split('\n')
    .filter((line) => /^(?:SF|LF|LH|BRF|BRH|FNF|FNH):/u.test(line))

/** A small package whose suite ran whole once, with Node's own counts and the raw files it counted. */
const wholeRun = (name: string, extra: Readonly<Record<string, string>> = {}): Whole => {
  const workspace = join(scratch, name)
  const raw = join(workspace, 'raw')
  for (const folder of ['src', 'test']) mkdirSync(join(workspace, folder), { recursive: true })
  const files = {
    'package.json': JSON.stringify({ type: 'module', scripts: { test: SCRIPT } }),
    'src/size.ts': SIZE,
    ...Object.fromEntries(Object.entries(TESTS).map(([file, text]) => [`test/${file}`, text])),
    ...extra,
  }
  for (const [file, text] of Object.entries(files)) writeFileSync(join(workspace, file), text)
  const { status } = spawnSync('sh', ['-c', SCRIPT], {
    cwd: workspace,
    env: {
      ...process.env,
      NODE_V8_COVERAGE: raw,
      PATH: `${join(root, 'node_modules/.bin')}${delimiter}${process.env.PATH ?? ''}`,
    },
  })
  return { workspace, status, files: readRaw(raw, workspace).files, counts: countsIn(workspace) }
}

/** Splits the raw files of a whole run over slices, as runners would hand them on. */
const dealt = (from: string, files: readonly File[], total: number): void => {
  for (let index = 1; index <= total; index += 1)
    writeSlice(
      join(from, `framework-${String(index)}`),
      { index, total },
      files.filter((_, at) => at % total === index - 1),
    )
}

let whole: Whole
before(() => {
  whole = wholeRun('whole')
})

void test("AC-145: the merged slices of one run give Node's own covered and total counts of lines, branches and functions per file", () => {
  assert.equal(whole.status, 0)
  assert.ok(whole.files.length >= 4, 'each test file left a raw file')
  assert.equal(whole.counts.length, 7)
  for (const total of [2, 3]) {
    const from = join(scratch, `slices-${String(total)}`)
    dealt(from, whole.files, total)
    rmSync(join(whole.workspace, 'coverage.lcov'))
    const merged = filesOf(from, 'framework', total)
    assert.deepEqual(
      merged.map(({ name }) => name).sort(),
      readdirSync(join(whole.workspace, 'raw'))
        .filter((name) => whole.files.some((file) => file.name === name))
        .sort(),
    )
    assert.equal(judgeFiles(whole.workspace, merged), 0)
    assert.deepEqual(countsIn(whole.workspace), whole.counts, String(total))
  }
})

void test('AC-145: the slices hand on paths, positions and counts, and no source text', () => {
  const from = join(scratch, 'slices-2/framework-1')
  for (const name of readdirSync(from))
    assert.doesNotMatch(readFileSync(join(from, name), 'utf8'), /toUpperCase|'large'/u, name)
})

void test('AC-145: one slice fewer, or one that is not whole, fails and names the slice', () => {
  const from = join(scratch, 'short')
  dealt(from, whole.files, 2)
  assert.throws(() => filesOf(from, 'framework', 3), /slice 1, 2, 3 of 3 of framework is missing/u)
  const run = (): { status: number | null; stderr: string } =>
    spawnSync(
      'node',
      ['scripts/coverage-merge.mjs', 'framework', '--slices', '2', '--from', from],
      { cwd: root, encoding: 'utf8' },
    )
  const manifest = join(from, 'framework-1/slice.json')
  const files = whole.files.filter((_, at) => at % 2 === 0).length
  writeFileSync(manifest, JSON.stringify({ index: 1, total: 2, files: files + 1 }))
  assert.match(run().stderr, /slice 1 of 2 of framework is missing or incomplete/u)
  rmSync(join(from, 'framework-2'), { recursive: true })
  const { status, stderr } = run()
  assert.equal(status, 1)
  assert.match(stderr, /slice 1, 2 of 2 of framework/u)
})

interface Suite {
  readonly testFiles: (workspace: string) => string[]
  readonly runFiles: (workspace: string, files: readonly string[], raw: string) => number
  readonly judge: (workspace: string, raw: string) => number
}

void test('AC-145: a file name or a folder with a space or a shell character is a name and never a command', async () => {
  const odd = "odd name;touch escaped; $(touch escaped) `touch escaped` & 'q'.test.ts"
  const from = join(scratch, "a checkout; $(touch escaped) & 'q'")
  mkdirSync(from)
  cpSync(join(root, 'scripts/coverage'), join(from, 'scripts/coverage'), { recursive: true })
  symlinkSync(join(root, 'node_modules'), join(from, 'node_modules'))
  const suite = (await import(
    pathToFileURL(join(from, 'scripts/coverage/suite.mjs')).href
  )) as Suite
  const workspace = join(from, 'package')
  for (const folder of ['src', 'test']) mkdirSync(join(workspace, folder), { recursive: true })
  writeFileSync(
    join(workspace, 'package.json'),
    JSON.stringify({ type: 'module', scripts: { test: SCRIPT } }),
  )
  writeFileSync(join(workspace, 'src/size.ts'), SIZE)
  writeFileSync(join(workspace, 'test', odd), TESTS['large.test.ts'])
  const raw = join(workspace, 'raw')
  const named = suite.testFiles(workspace)
  assert.deepEqual(named, [`test/${odd}`])
  assert.equal(suite.runFiles(workspace, named, raw), 0)
  const { files } = readRaw(raw, workspace)
  assert.ok(files.length > 0, 'the test of that name ran and left its coverage')
  assert.equal(suite.judge(workspace, raw), 1, 'one file alone is under the floor')
  assert.ok(countsIn(workspace).includes('LF:11'), 'its coverage was read and judged')
  assert.ok(!existsSync(join(workspace, 'escaped')), 'nothing in a name ran')
})

void test('AC-145: a test script that needs a shell is refused by its words, not run in part', async () => {
  const { runFiles } = (await load('../scripts/coverage/suite.mjs')) as Suite
  const workspace = join(scratch, 'shell-script')
  mkdirSync(workspace)
  for (const extra of [' > out.txt', ' | cat', ' $HOME', ' ; true', " 'open", ' || true']) {
    const scripts = { test: `${SCRIPT}${extra}` }
    writeFileSync(join(workspace, 'package.json'), JSON.stringify({ scripts }))
    assert.throws(() => runFiles(workspace, ['test/a.test.ts'], scratch), /needs a shell/u, extra)
  }
})

void test('AC-145: a file under the floor fails the merged run as it fails the whole one', () => {
  const low = wholeRun('low', {
    'src/low.ts': LOW,
    'test/low.test.ts': asks('low', 'low(1)', 'one'),
  })
  assert.equal(low.status, 1)
  const from = join(scratch, 'low-slices')
  dealt(from, low.files, 2)
  assert.equal(judgeFiles(low.workspace, filesOf(from, 'framework', 2)), 1)
  assert.deepEqual(countsIn(low.workspace), low.counts)
})

void test('a half written coverage file is left out, unless it alone holds a source', () => {
  const raw = join(whole.workspace, 'raw')
  const url = (file: string): string => new URL(`file://${join(whole.workspace, 'src', file)}`).href
  const broken = join(raw, 'coverage-1-0000000000001-0.json')
  writeFileSync(broken, `{"result":[{"url":"${url('size.ts')}","functions":[{"func`)
  const read = readRaw(raw, whole.workspace)
  assert.deepEqual(read.broken, ['coverage-1-0000000000001-0.json'])
  assert.equal(read.files.length, whole.files.length)
  appendFileSync(broken, `{"url":"${url('hidden.ts')}"`)
  assert.throws(
    () => readRaw(raw, whole.workspace),
    /Only a half written coverage file holds .*hidden\.ts/u,
  )
})
