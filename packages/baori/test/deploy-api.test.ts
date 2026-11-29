import assert from 'node:assert/strict'
import childProcess, { spawnSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { syncBuiltinESMExports } from 'node:module'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import * as library from '../src/deploy.js'
import { DeploySetUpError, setUpServer, type SetUpOptions } from '../src/deploy.js'
import { deployCommand } from '../src/cli/deploy/deploy-command.js'
import { deployFlagsOf } from '../src/cli/deploy/deploy-flags.js'
import { main } from '../src/cli/main.js'
import { keep } from './cli-support.js'
import { fakePresence, goRuns, project, runtime, seen } from './ship/first-policy-support.js'
import { installedOutside, packedFiles } from './ship/deploy-api-support.js'

const pkg = fileURLToPath(new URL('..', import.meta.url))
const address = 'http://127.0.0.1:8443'

/** Every child process the library might start, recorded instead of run. */
function noChildren(): { started: string[]; restore: () => void } {
  const started: string[] = []
  const real = { spawn: childProcess.spawn, execFile: childProcess.execFile }
  const record = (name: string): never => {
    started.push(name)
    throw new Error(`a child process ran: ${name}`)
  }
  Object.assign(childProcess, { spawn: record, execFile: record })
  syncBuiltinESMExports()
  return {
    started,
    restore: () => {
      Object.assign(childProcess, real)
      syncBuiltinESMExports()
    },
  }
}

/** A server set-up on fakes: a project folder, the fake presence helper and what was seen. */
function onFakes(status: number | 'down' = 201, body = '') {
  const p = project()
  const saw = seen()
  const options: SetUpOptions = {
    ...fakePresence(saw),
    target: 'server',
    to: address,
    presenceKey: p.keyFile,
    root: p.root,
    state: join(p.root, 'state.json'),
    fetch: runtime(saw, status, body),
    say: p.io.out,
    warn: p.io.err,
  }
  return { p, saw, options }
}

const goFails = (step: string, message: string) => () =>
  Promise.resolve({
    stdout: `${JSON.stringify({ ok: false, step, code: 'install-failed', message, recover: 'Run it again.' })}\n`,
    stderr: '',
    code: 2,
  })

// @obligation AC-10 MS-20
void test('AC-10 (MS-20): baori/deploy imports from the packed package installed outside this repo and its pin check runs there', () => {
  const outside = installedOutside(pkg)
  try {
    const script = `import('baori/deploy').then(async (m) => {
      const names = Object.keys(m).sort()
      const resolved = import.meta.resolve('baori/deploy')
      const noRunner = await m.setUpServer({ target: 'server' }).catch((e) => e.failure)
      const estimate = await m.setUpServer({ target: 'server', estimate: true }, () =>
        Promise.resolve({ stdout: JSON.stringify({ ok: true, digest: '', estimate: { line: 'about 1', basis: [] } }), stderr: '', code: 0 }))
      console.log(JSON.stringify({ names, resolved, noRunner, kind: estimate.kind }))
    })`
    const ran = spawnSync(process.execPath, ['--input-type=module', '-e', script], {
      cwd: outside.root,
      encoding: 'utf8',
      env: { PATH: process.env.PATH ?? '' },
    })
    assert.equal(ran.status, 0, ran.stderr)
    const said = JSON.parse(ran.stdout) as Record<string, unknown>
    assert.deepEqual(said.names, ['DeploySetUpError', 'setUpServer'])
    assert.match(String(said.resolved), /node_modules\/baori\/dist\/deploy\.js$/u)
    assert.equal(said.noRunner, 'no-runner')
    assert.equal(said.kind, 'estimate')
    assert.equal(existsSync(join(outside.root, 'runtime')), false)
  } finally {
    outside.drop()
  }
})

// @obligation AC-20
void test('AC-20: npm pack of baori ships runtime-pin.json, release-key.pub and dist/deploy.js', () => {
  const files = packedFiles(pkg)
  for (const file of ['runtime-pin.json', 'release-key.pub', 'dist/deploy.js'])
    assert.ok(files.includes(file), file)
})

// @obligation AC-11
void test('AC-11: ./deploy is exported like ./api, and baori deploy reaches the set-up only through setUpServer', () => {
  const manifest = JSON.parse(readFileSync(join(pkg, 'package.json'), 'utf8')) as {
    exports: Record<string, Record<string, string>>
  }
  assert.deepEqual(manifest.exports['./deploy'], {
    types: './dist/deploy.d.ts',
    import: './dist/deploy.js',
  })
  assert.deepEqual(
    Object.keys(manifest.exports['./deploy'] ?? {}),
    Object.keys(manifest.exports['./api'] ?? {}),
  )
  const mainText = readFileSync(join(pkg, 'src/cli/main.ts'), 'utf8')
  assert.match(mainText, /\['deploy', \(rest, io, seams\) => deployCommand\(/u)
  const adapter = readFileSync(join(pkg, 'src/cli/deploy/deploy-command.ts'), 'utf8')
  assert.match(adapter, /import \{ DeploySetUpError, setUpServer \} from '..\/..\/deploy.js'/u)
  for (const step of ['first-send', "first-policy.js'\n", 'aws-image', 'go-args', 'go-result'])
    assert.doesNotMatch(adapter, new RegExp(`import \\{[^}]*\\} from '\\./[^']*${step}`, 'u'))
})

// @obligation AC-12 MS-21
void test('AC-12 (MS-21): with no runner the set-up fails at once, with no network call and no look for runtime/', async () => {
  const { p, saw, options } = onFakes()
  try {
    const error = await setUpServer(options, undefined as never).catch((e: unknown) => e)
    assert.ok(error instanceof DeploySetUpError)
    assert.equal(error.failure, 'no-runner')
    assert.match(error.message, /needs a Go deploy runner/u)
    assert.deepEqual([saw.puts.length, saw.signs.count], [0, 0])
    for (const file of ['src/deploy.ts', 'src/deploy/set-up.ts', 'src/deploy/set-up-runner.ts'])
      assert.doesNotMatch(
        readFileSync(join(pkg, file), 'utf8'),
        /go-runner|'runtime'|\/runtime['/]/u,
      )
  } finally {
    p.drop()
  }
})

// @obligation AC-13 MS-22
void test('AC-13 (MS-22): a fake runner and fake fetch reach the first policy send, and no child process runs', async () => {
  const { p, saw, options } = onFakes()
  const children = noChildren()
  try {
    const result = await setUpServer(options, goRuns(saw))
    assert.equal(result.kind, 'enrolled')
    assert.equal(saw.puts.length, 1)
    assert.equal(saw.go.length, 1)
    assert.deepEqual(children.started, [])
  } finally {
    children.restore()
    p.drop()
  }
})

// @obligation AC-14
void test('AC-14: two missing answers come back together before any step, with no prompt and no exit', async () => {
  const { p, saw, options } = onFakes()
  const exit = Object.getOwnPropertyDescriptor(process, 'exit')
  let exited = false
  Object.defineProperty(process, 'exit', {
    configurable: true,
    value: () => {
      exited = true
    },
  })
  try {
    const rest = Object.fromEntries(
      Object.entries(options).filter(([name]) => name !== 'to' && name !== 'presenceKey'),
    )
    const error = await setUpServer(rest, goRuns(saw)).catch((e: unknown) => e)
    assert.ok(error instanceof DeploySetUpError)
    assert.deepEqual([error.failure, error.missing], ['missing-answers', ['to', 'presenceKey']])
    assert.deepEqual([saw.go.length, saw.puts.length, exited], [0, 0, false])
  } finally {
    if (exit !== undefined) Object.defineProperty(process, 'exit', exit)
    p.drop()
  }
})

// @obligation AC-15
void test('AC-15: a server that already holds a policy keeps it: the runtime updates and the result is already-enrolled', async () => {
  const { p, saw, options } = onFakes(409, '{"code":"first-policy-already-enrolled"}')
  try {
    const result = await setUpServer(options, goRuns(saw))
    assert.equal(result.kind, 'already-enrolled')
    assert.equal(saw.go.length, 1)
    assert.equal(existsSync(join(p.root, '.baori/trust/trust-policy.json')), false)
    assert.ok(
      p.io.lines.includes(
        'this runtime already holds a trust policy, so only the runtime was updated',
      ),
    )
  } finally {
    p.drop()
  }
})

// @obligation AC-16 AC-19 MS-23
void test('AC-16 AC-19 (MS-23): a runner that fails after the install began gives the same named step as the CLI, through that runner only', async () => {
  const { p, saw, options } = onFakes()
  const children = noChildren()
  try {
    const runner = goFails(
      'roll back to a kept release',
      'the install failed and the kept runtime is back',
    )
    const error = await setUpServer(options, runner).catch((e: unknown) => e)
    assert.ok(error instanceof DeploySetUpError)
    assert.deepEqual(
      [error.step, error.failedCode],
      ['roll back to a kept release', 'install-failed'],
    )
    const flags = deployFlagsOf([
      '--target',
      'server',
      '--to',
      address,
      '--presence-key',
      p.keyFile,
      '--state',
      String(options.state),
    ])
    const cli = await deployCommand(flags, p.io, {
      ...fakePresence(saw),
      runDeploy: runner,
      fetch: runtime(saw, 201),
    }).catch((e: unknown) => e)
    assert.equal((cli as Error).message, error.message)
    assert.deepEqual([children.started, saw.puts.length], [[], 0])
  } finally {
    children.restore()
    p.drop()
  }
})

// @obligation AC-17 AC-18
void test('AC-17 AC-18: a failed policy send names its step, keeps the policy for a rerun, and the caller can call again', async () => {
  const { p, saw, options } = onFakes('down')
  try {
    const error = await setUpServer(options, goRuns(saw)).catch((e: unknown) => e)
    assert.ok(error instanceof DeploySetUpError)
    assert.deepEqual(
      [error.step, error.failedCode],
      ['send the first trust policy', 'first-policy-not-sent'],
    )
    assert.ok(existsSync(join(p.root, '.baori/trust/trust-policy.json')))
    const again = await setUpServer({ ...options, fetch: runtime(saw, 201) }, goRuns(saw))
    assert.equal(again.kind, 'enrolled')
    assert.equal(saw.signs.count, 1)
  } finally {
    p.drop()
  }
})

// @obligation AC-22
void test('AC-22: credentials and the enrolment code never reach a line, a result or an error', async () => {
  const secret = 'sentinel-secret-value'
  const code = 'sentinel-enrolment-code'
  const env = (name: string): string | undefined => (name.startsWith('SENT_') ? secret : undefined)
  const echo = `{"ok":true,"step":"deploy","digest":"sha256:aa","kept":["${secret}","${code}"]}`
  for (const run of [
    { status: 201 as const, runner: (saw: ReturnType<typeof seen>) => goRuns(saw, echo) },
    { status: 'down' as const, runner: (saw: ReturnType<typeof seen>) => goRuns(saw, echo) },
    { status: 201 as const, runner: () => goFails('install the runtime', `${secret} ${code}`) },
  ]) {
    const { p, saw, options } = onFakes(run.status)
    try {
      const given = { ...options, credentials: 'env:SENT_', env, enrolmentCode: code }
      const ended = await setUpServer(given, run.runner(saw)).then(
        (result) => JSON.stringify(result),
        (error: unknown) => (error as Error).message,
      )
      const seenText = [ended, ...p.io.lines, ...p.io.errors].join('\n')
      assert.doesNotMatch(seenText, new RegExp(`${secret}|${code}`, 'u'))
    } finally {
      p.drop()
    }
  }
})

// @obligation AC-23
void test('AC-23: baori deploy prints the same lines and exit codes through the library', async () => {
  const { p, saw, options } = onFakes()
  try {
    const args = [
      'deploy',
      '--target',
      'server',
      '--to',
      address,
      '--presence-key',
      p.keyFile,
      '--state',
      String(options.state),
    ]
    const io = keep(p.root)
    const code = await main(args, io, {
      buildGuard: () => Promise.resolve(''),
      ...fakePresence(saw),
      runDeploy: goRuns(saw),
      fetch: runtime(saw, 201),
    })
    assert.equal(code, 0)
    assert.ok(io.lines.includes('deployed sha256:aa on server for production'))
    const refused = await main(['deploy', '--target', 'server'], keep(p.root), {
      buildGuard: () => Promise.resolve(''),
    })
    assert.equal(refused, 1)
    assert.equal(typeof library.setUpServer, 'function')
  } finally {
    p.drop()
  }
})
