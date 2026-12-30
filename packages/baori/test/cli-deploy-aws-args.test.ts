import assert from 'node:assert/strict'
import { mkdirSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { runTool } from '../src/cli/build/image/run-tool.js'
import { deployCommand, type RunDeploy } from '../src/cli/deploy/deploy-command.js'
import { deployFlagsOf } from '../src/cli/deploy/deploy-flags.js'
import { goArgsOf } from '../src/cli/deploy/go-args.js'
import { main } from '../src/cli/main.js'
import { keep } from './cli-support.js'
import { folder } from './ship/release-support.js'

const runtimeFolder = fileURLToPath(new URL('../../../runtime', import.meta.url))
const planted = 'planted-secret-access-key'
const awsArgs = (credentials: string, ...more: string[]): string[] => [
  'deploy',
  '--target',
  'aws',
  '--estimate',
  '--credentials',
  credentials,
  '--account',
  '123456789012',
  '--region',
  'eu-west-3',
  ...more,
]

interface Ran {
  readonly code: number
  readonly printed: string
  readonly sent: readonly (readonly string[])[]
}

const estimated = JSON.stringify({
  ok: true,
  step: 'estimate',
  code: '',
  message: '',
  recover: '',
  digest: '',
  estimate: { line: 'estimate: 1.00 a month', basis: [] },
})

async function deploy(args: readonly string[]): Promise<Ran> {
  const io = keep(tmpdir())
  const sent: string[][] = []
  const runDeploy: RunDeploy = (given) => {
    sent.push([...given])
    return Promise.resolve({ stdout: estimated, stderr: '', code: 0 })
  }
  const env = (name: string): string | undefined =>
    ({ SANDBOX_AWS_SECRET_ACCESS_KEY: planted, AWS_SECRET_ACCESS_KEY: planted })[name]
  const code = await main(args, io, {
    buildGuard: () => Promise.reject(new Error('no guard')),
    runDeploy,
    verifyImage: () => Promise.reject(new Error('nothing is verified')),
    env,
  })
  return { code, printed: [...io.lines, ...io.errors].join('\n'), sent }
}

interface Parsed {
  readonly Target: string
  readonly Account: string
  readonly Region: string
  readonly Credentials: string
  readonly Estimate: boolean
  readonly Lanes: number
  readonly Reserved: number
  readonly MemoryMB: number
  readonly Application: string
  readonly Owner: string
  readonly Claim: boolean
}

/** Runs the argument list through runtime/cmd/deploy's own flag parser, in a Go test that prints what it read. */
async function goParsed(args: readonly string[]): Promise<Parsed> {
  const ran = await runTool('go', {
    args: ['test', '-count=1', '-run', '^TestTheCLIArgumentListParses$', '-v', './cmd/deploy/'],
    cwd: runtimeFolder,
    env: { BAORI_DEPLOY_CLI_ARGS: JSON.stringify(args) },
  })
  const line = ran.stdout.split('\n').find((one) => one.startsWith('baori-deploy-parsed '))
  assert.ok(
    line !== undefined,
    `the Go flag parser refused the arguments:\n${ran.stdout}${ran.stderr}`,
  )
  return JSON.parse(line.slice('baori-deploy-parsed '.length)) as Parsed
}

// @obligation AC-27
// @obligation AC-30
void test('AC-27 AC-30: the CLI argument list for --target aws goes through the Go command flag parser unchanged', async () => {
  for (const credentials of ['env', 'env:SANDBOX_']) {
    const ran = await deploy(awsArgs(credentials))
    assert.equal(ran.code, 0, ran.printed)
    const [args] = ran.sent
    assert.ok(args !== undefined)
    assert.ok(!args.includes('--state'), args.join(' '))
    const parsed = await goParsed(args)
    assert.deepEqual(
      [parsed.Target, parsed.Account, parsed.Region, parsed.Credentials, parsed.Estimate],
      ['aws', '123456789012', 'eu-west-3', credentials, true],
    )
  }
})

// @obligation AC-48
void test('AC-48: the project name goes to the Go command as the owner, beside any --application or --claim-environment', async () => {
  const f = folder()
  try {
    const parsedOf = (...more: string[]): Promise<Parsed> =>
      goParsed(
        goArgsOf({ flags: deployFlagsOf(awsArgs('env', ...more).slice(1)), io: keep(f.root) }),
      )
    writeFileSync(join(f.root, 'package.json'), '{"name":"@acme/shop"}')
    const plain = await parsedOf()
    assert.deepEqual([plain.Application, plain.Owner, plain.Claim], ['', 'shop', false])
    mkdirSync(join(f.root, '.baori/pinned'), { recursive: true })
    writeFileSync(
      join(f.root, '.baori/pinned/project.json'),
      '{"id":"P-01M8C40D2S6ANM5SDXQ5VNPSYS","name":"first-name"}',
    )
    const named = await parsedOf('--application', 'desk')
    assert.deepEqual([named.Application, named.Owner, named.Claim], ['desk', 'first-name', false])
    assert.equal((await parsedOf('--claim-environment')).Claim, true)
  } finally {
    f.drop()
  }
})

void test('AC-18: an estimate passes --lanes, --reserved and --memory-mb to the Go command, and a wrong size is refused by name', async () => {
  const size = ['--lanes', '4', '--reserved', '0', '--memory-mb', '2048']
  const ran = await deploy(awsArgs('env', ...size))
  assert.equal(ran.code, 0, ran.printed)
  const parsed = await goParsed(ran.sent[0] ?? [])
  assert.deepEqual([parsed.Lanes, parsed.Reserved, parsed.MemoryMB], [4, 0, 2048])
  for (const [flag, value] of [
    ['lanes', '0'],
    ['reserved', '1.5'],
    ['memory-mb', 'many'],
    ['lanes', ''],
  ] as const) {
    const refused = await deploy(awsArgs('env', `--${flag}=${value}`))
    assert.equal(refused.code, 1)
    assert.match(refused.printed, new RegExp(`--${flag} takes a whole number`, 'u'))
    assert.equal(refused.sent.length, 0)
  }
  const installing = awsArgs('env', '--lanes', '4').filter((arg) => arg !== '--estimate')
  const refused = await deploy([...installing, '--to', 'https://agents.example'])
  assert.match(refused.printed, /--lanes sizes an estimate, so it needs --estimate/u)
  assert.equal(refused.sent.length, 0)
})

// @obligation AC-28
void test('AC-28: --state with --target aws is refused by name before anything is checked or run', async () => {
  const ran = await deploy(awsArgs('env', '--state', join(tmpdir(), 'state.json')))
  assert.equal(ran.code, 1)
  await assert.rejects(
    deployCommand(deployFlagsOf(awsArgs('env', '--state', 's.json').slice(1)), keep(tmpdir())),
    { code: 'deploy-aws-state' },
  )
  assert.match(ran.printed, /keeps no local state file/)
  assert.equal(ran.sent.length, 0)
})

// @obligation AC-29
void test('AC-29: --target aws without --account or --region, or either with another target, fails naming the flag', async () => {
  const without = (flag: string): string[] => {
    const args = awsArgs('env')
    args.splice(args.indexOf(`--${flag}`), 2)
    return args
  }
  for (const flag of ['account', 'region']) {
    const ran = await deploy(without(flag))
    assert.equal(ran.code, 1)
    assert.match(ran.printed, new RegExp(`needs --${flag}`))
    assert.equal(ran.sent.length, 0)
    const server = await deploy(['deploy', '--target', 'server', '--estimate', `--${flag}`, 'x'])
    assert.equal(server.code, 1)
    assert.match(server.printed, new RegExp(`does not read --${flag}`))
    assert.equal(server.sent.length, 0)
  }
})

// @obligation AC-31
void test('AC-31: with --credentials env:PREFIX no secret value reaches the Go command arguments or the output', async () => {
  const ran = await deploy(awsArgs('env:SANDBOX_'))
  assert.equal(ran.code, 0, ran.printed)
  assert.ok(!ran.sent.flat().join(' ').includes(planted))
  assert.ok(!ran.printed.includes(planted))
  assert.ok(ran.sent.flat().includes('env:SANDBOX_'))
})

void test('the server target still gets its state file and its credentials reference unchanged', async () => {
  const ran = await deploy([
    'deploy',
    '--target',
    'server',
    '--estimate',
    '--credentials',
    'BAORI_MEMORY_KEY',
  ])
  assert.equal(ran.code, 0, ran.printed)
  const [args] = ran.sent
  assert.ok(
    args?.includes('--state') === true && args.includes('BAORI_MEMORY_KEY'),
    args?.join(' '),
  )
  assert.ok(!args.includes('--account'))
})
