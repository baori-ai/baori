import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { existsSync, globSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, relative } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const BASE = '7debb66d83f1e680fdffb4e4744b17ab42737121'
const GOLDEN = 'packages/contract/examples/refund/plan.json'
const git = (...args: string[]): string =>
  execFileSync('git', args, { cwd: root, encoding: 'utf8' })
const lines = (text: string): string[] => text.split('\n').filter((line) => line !== '')
const tree = (): string[] =>
  lines(git('ls-files', '-c', '-o', '--exclude-standard')).filter((file) =>
    existsSync(join(root, file)),
  )

const baseWithheld = (): string | undefined => {
  const known = spawnSync('git', ['cat-file', '-e', `${BASE}^{commit}`], { cwd: root })
  if (known.status !== 0) return `the base commit ${BASE} is not in this clone`
  const later = git('log', '--format=%H', `${BASE}..HEAD`, '--', GOLDEN)
  return later === '' ? undefined : `a commit after ${BASE} changed ${GOLDEN}`
}
const ac3 = { skip: baseWithheld() ?? false }

void test('AC-3: the golden has one added line and none removed since the base commit', ac3, () => {
  assert.deepEqual(lines(git('diff', '--numstat', BASE, '--', GOLDEN)), [`1\t0\t${GOLDEN}`])
})

void test('AC-3: the one added line is the module, directly after namespace', ac3, () => {
  const changed = lines(git('diff', '--unified=1', BASE, '--', GOLDEN))
  const added = changed.findIndex((line) => line.startsWith('+ '))
  assert.equal(changed[added], '+  "module": "support",')
  assert.equal(changed[added - 1], '   "namespace": "com.acme",')
})

const STUB =
  'data:text/javascript,export const before=()=>{};export const after=()=>{};' +
  'export const mock={timers:{enable(){},tick(){},reset(){}}};' +
  'export const afterEach=()=>{};export const beforeEach=()=>{};' +
  "export const describe=(_n,f)=>{if(typeof f==='function')f()};export const test=()=>{" +
  'globalThis.counted=(globalThis.counted??0)+1;return Promise.resolve()}'
/**
 * The child processes a counted file sees: only a node child that runs no tests starts, as a config
 * file is read in one; every other run (go test, go build, golangci-lint, npx, a node --test run)
 * answers at once with nothing, so a file that starts its runs when it is imported starts no second
 * copy of them beside the suite.
 */
const NO_RUNS =
  "data:text/javascript,import * as real from 'node:child_process';import { EventEmitter } from 'node:events';" +
  "const held=(f,a)=>!((f==='node'||f===process.execPath)&&!(Array.isArray(a[0])&&a[0].includes('--test')));" +
  "const none={status:0,signal:null,stdout:'',stderr:'',output:[null,'',''],pid:0};" +
  'const ended=()=>{const k=new EventEmitter();k.stdout=new EventEmitter();k.stderr=new EventEmitter();' +
  'k.stdout.setEncoding=()=>k.stdout;k.stderr.setEncoding=()=>k.stderr;k.kill=()=>true;k.pid=0;' +
  "setImmediate(()=>{k.emit('exit',0,null);k.emit('close',0,null)});return k};" +
  "const answered=(a)=>{const cb=a.findLast((x)=>typeof x==='function');const k=ended();" +
  "if(cb)setImmediate(()=>cb(null,'',''));return k};" +
  'export const spawnSync=(f,...a)=>held(f,a)?none:real.spawnSync(f,...a);' +
  "export const execFileSync=(f,...a)=>held(f,a)?'':real.execFileSync(f,...a);" +
  'export const execFile=(f,...a)=>held(f,a)?answered(a):real.execFile(f,...a);' +
  "const custom=Symbol.for('nodejs.util.promisify.custom');const own=real.execFile[custom];" +
  "execFile[custom]=(f,...a)=>held(f,a)?Promise.resolve({stdout:'',stderr:''}):own(f,...a);" +
  'export const spawn=(f,...a)=>held(f,a)?ended():real.spawn(f,...a);' +
  'export const execSync=real.execSync;export const exec=real.exec;export const fork=real.fork;' +
  'export default {...real,spawnSync,execFileSync,execFile,spawn}'
const COUNTER =
  "data:text/javascript,import { registerHooks } from 'node:module';" +
  "process.on('exit',()=>process.stdout.write('COUNT '+(globalThis.counted??0)));" +
  'const own=(c)=>{const p=c.parentURL??"";return p.startsWith("file:")&&!p.includes("/node_modules/")};' +
  `registerHooks({resolve(s,c,n){if(s==='node:test')return{url:${JSON.stringify(STUB)},shortCircuit:true};` +
  `if((s==='node:child_process'||s==='child_process')&&own(c))return{url:${JSON.stringify(NO_RUNS)},` +
  'shortCircuit:true};return n(s,c)}})'

/** The test file globs that end a test script: its last words that name test files. */
const globsOf = (words: readonly string[]): string[] => {
  const from = words.findLastIndex((word) => !/\.test\.\w+$/u.test(word))
  return words.slice(from + 1)
}

/** How many tests the files of a test script's own glob register, none of them run and no test, build or lint run started. */
const registered = (cwd: string, script: string): number => {
  const scripts = (
    JSON.parse(readFileSync(join(root, cwd, 'package.json'), 'utf8')) as {
      scripts: Record<string, string>
    }
  ).scripts
  const words = (scripts[script] ?? '').split(' ')
  const globs = words.at(-1) === 'scripts/test-tooling.mjs' ? ['test/*.test.ts'] : globsOf(words)
  const files = globs.flatMap((glob) => globSync(glob, { cwd: join(root, cwd) }))
  const code = `for (const f of ${JSON.stringify(files)}) await import(process.cwd()+'/'+f)`
  const args = ['--import', 'tsx', '--import', COUNTER, '--input-type=module', '-e', code]
  const scratch = mkdtempSync(join(tmpdir(), 'baori-count-'))
  try {
    const env = { ...process.env, TMPDIR: scratch }
    const output = execFileSync('node', args, { cwd: join(root, cwd), encoding: 'utf8', env })
    return Number(/COUNT (\d+)$/.exec(output)?.[1])
  } finally {
    rmSync(scratch, { recursive: true, force: true })
  }
}

const suites = [
  ['packages/contract', 'test', 18],
  ['packages/baori', 'test', 294],
  ['examples/acme-shop/agents', 'test', 36],
  ['.', 'test:tooling', 110],
] as const

for (const [cwd, script, before] of suites) {
  void test(`AC-21: the suite in ${cwd} has at least the ${String(before)} tests of main`, () => {
    assert.ok(registered(cwd, script) >= before)
  })
}

const RUNS_AT_IMPORT =
  "import { execFileSync } from 'node:child_process'\nimport { test } from 'node:test'\n" +
  "if (execFileSync('go', ['env', 'GOVERSION'], { encoding: 'utf8' }) === '') test('no go run', () => {})\n" +
  "const read = execFileSync(process.execPath, ['-e', 'process.stdout.write(String(1))'], { encoding: 'utf8' })\n" +
  "if (read === '1') test('a node child that runs no tests still answers', () => {})\n"

void test('AC-21: counting a file that starts a Go run when imported starts none, and a node read still runs', () => {
  const fixture = mkdtempSync(join(root, 'test/__fixtures__/tmp-'))
  try {
    writeFileSync(join(fixture, 'package.json'), '{"scripts":{"test":"node --test runs.test.mjs"}}')
    writeFileSync(join(fixture, 'runs.test.mjs'), RUNS_AT_IMPORT)
    assert.equal(registered(relative(root, fixture), 'test'), 2)
  } finally {
    rmSync(fixture, { recursive: true, force: true })
  }
})

void test('AC-21: the Go suite has at least the 459 test functions of main', () => {
  const output = execFileSync('go', ['test', '-list', '.*', './...'], {
    cwd: join(root, 'runtime'),
    encoding: 'utf8',
  })
  assert.ok(lines(output).filter((line) => line.startsWith('Test')).length >= 459)
})

const OWNER_TABLE = [
  'app/support/agents/refund/Refund.ts',
  'app/support/agents/refund/agent.yaml',
  'app/support/agents/fraud-check/FraudCheck.ts',
  'app/support/agents/fraud-check/agent.yaml',
  'app/support/schemas/Ticket.ts',
  'app/support/schemas/RefundResult.ts',
  'app/support/schemas/RefundOutcome.ts',
  'app/support/schemas/Reply.ts',
  'app/support/schemas/Verdict.ts',
  'app/support/steps/ClassifyTicket.ts',
  'app/support/tools/IssueRefund.ts',
  'app/support/approvals/LargeRefund.ts',
  'app/support/notifications/RefundIssued.ts',
  'app/schemas/Order.ts',
  'app/schemas/Customer.ts',
  'app/fakes/payments.ts',
  'app/fakes/shop.ts',
  'tests/support/refund-plan.test.ts',
  'tests/support/fixtures/project.ts',
]

void test('AC-22: every target of the owner table exists', () => {
  const files = new Set(tree())
  const missing = OWNER_TABLE.filter((file) => !files.has(`examples/acme-shop/agents/${file}`))
  assert.deepEqual(missing, [])
})

void test('AC-22: nothing of the old layout is left in the example: the app is all under agents/', () => {
  const root = tree()
    .filter((file) => file.startsWith('examples/acme-shop/'))
    .map((file) => file.split('/')[2] ?? '')
  assert.deepEqual([...new Set(root)].sort(), ['.gitignore', 'README.md', 'agents'])
  const app = tree()
    .filter((file) => file.startsWith('examples/acme-shop/agents/'))
    .map((file) => file.split('/')[3] ?? '')
  assert.deepEqual([...new Set(app)].sort(), [
    '.env.example',
    'app',
    'baori.config.ts',
    'config',
    'entries',
    'knowledge',
    'package.json',
    'tests',
    'tsconfig.json',
  ])
})

void test('AC-22: framework tests stay in test/ and no package has a tests/ folder', () => {
  const files = tree()
  for (const home of ['test/', 'packages/contract/test/', 'packages/baori/test/']) {
    assert.ok(
      files.some((file) => file.startsWith(home) && file.endsWith('.test.ts')),
      home,
    )
  }
  assert.deepEqual(
    files.filter((file) => /^packages\/[^/]+\/tests\//.test(file)),
    [],
  )
})

const passes = (command: string, ...args: string[]): void => {
  const run = spawnSync(command, args, { cwd: root, encoding: 'utf8' })
  assert.equal(run.status, 0, `${command} ${args.join(' ')}:\n${run.stdout}${run.stderr}`)
}

void test('AC-29: the type check passes on every project', () => {
  for (const project of ['packages/contract', 'packages/baori', 'examples/acme-shop/agents']) {
    passes(join(root, 'node_modules/.bin/tsc'), '-p', project, '--noEmit')
  }
})

for (const script of ['lint', 'format:check', 'duplicates']) {
  void test(`AC-29: npm run ${script} passes`, () => {
    passes('npm', 'run', script)
  })
}

const scanned = (): string[] => {
  const changed = lines(git('diff', '--name-only', BASE))
  const untracked = lines(git('ls-files', '-o', '--exclude-standard'))
  return [...changed, ...untracked].filter((file) => existsSync(join(root, file)))
}

const findingsOf = (script: string, files: string[]): unknown[] => {
  const input = JSON.stringify({ projectRoot: root, files })
  const path = join(root, '.paqad/scripts/rules/baori', script)
  const output = execFileSync('node', [path], { input, encoding: 'utf8' })
  return (JSON.parse(output) as { findings: unknown[] }).findings
}

void test('AC-29: no changed file holds an em dash', () => {
  assert.deepEqual(findingsOf('constitution/001-no-em-dash.mjs', scanned()), [])
})

void test('AC-29: no changed file holds a code comment', () => {
  const files = scanned()
  assert.deepEqual(findingsOf('code-shape/001-no-code-comments-ts.mjs', files), [])
  assert.deepEqual(findingsOf('code-shape/002-no-code-comments-go.mjs', files), [])
})

void test('AC-29: the example entries in knip.json are those FR-28 requires, with the acme-shop pattern hardening sweep 2 FR-22 fixed', () => {
  const knip = JSON.parse(readFileSync(join(root, 'knip.json'), 'utf8')) as {
    workspaces: Record<string, { entry: string[] }>
  }
  const entry = knip.workspaces['examples/acme-shop/agents']?.entry ?? []
  assert.deepEqual(entry, [
    'app/*/agents/*/*.ts',
    'app/fakes/*.ts',
    'baori.config.ts',
    'config/**/*.ts',
    'tests/*/*.test.ts',
    'tests/*/fixtures/*.ts',
  ])
  const unmatched = entry.filter(
    (glob) => globSync(glob, { cwd: join(root, 'examples/acme-shop/agents') }).length === 0,
  )
  assert.deepEqual(unmatched, [])
})

const OLD_PATHS = [
  /examples\/acme-shop\/(?:agents|tools|steps|schemas|systems|approvals|notifications|test)\//,
  /(?<![\w/-])agents\/(?:refund|fraud-check)\/(?:agent\.(?:ts|yaml)|Ticket\.ts|RefundResult\.ts)/,
  /(?<![\w/-])test\/(?:refund-plan|fraud-check|reconcile|wrong-wiring|context-types)\.test\.ts/,
  /(?<![\w/-])systems\/(?:shop|payments)\.ts/,
  /(?<![\w/-])schemas\/(?:order|customer|refund-outcome|reply|verdict)\.ts/,
]
const RECORDS =
  /^docs\/(?:requirements|rules-analysis|decisions-during-build|design\/|instructions\/tech-debt\/)/

const oldPathsIn = (text: string): RegExp[] => OLD_PATHS.filter((path) => path.test(text))

void test('AC-31: the search for old example paths does see one', () => {
  assert.equal(oldPathsIn('It is in examples/acme-shop/systems/shop.ts').length, 1)
  assert.equal(oldPathsIn('It is in examples/acme-shop/app/fakes/shop.ts').length, 0)
})

void test('AC-31: no doc names an old example path, outside the records', () => {
  const docs = tree().filter(
    (file) =>
      /^(?:docs|packages|examples)\/.*\.md$/.test(file) &&
      !RECORDS.test(file) &&
      !file.startsWith('docs/instructions/rules/'),
  )
  assert.ok(docs.length > 0)
  const stale = docs.filter((file) => oldPathsIn(readFileSync(join(root, file), 'utf8')).length > 0)
  assert.deepEqual(stale, [])
})

const OPEN_NOTES = ['TD-01M6KN4AVTG8Q8BGKGW8X9CY57', 'TD-01M6K2XMXWZJ2YPDH81QKDYEEE']

void test('AC-31: the open debt notes point at files that exist', () => {
  for (const note of OPEN_NOTES) {
    const text = readFileSync(join(root, `docs/instructions/tech-debt/${note}.md`), 'utf8')
    const listed = [...text.matchAll(/^ {2}- "([^"]+)"$/gm)].map(([, file = '']) => file)
    const named = [...text.matchAll(/examples\/acme-shop\/[\w./-]+\.\w+/g)].map(([file]) => file)
    assert.ok(listed.length > 0, note)
    assert.deepEqual(
      [...listed, ...named].filter((file) => !existsSync(join(root, file))),
      [],
      note,
    )
  }
})
