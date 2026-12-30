// @obligation AC-119
// @obligation AC-120
import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import {
  copyFileSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

import { parse } from 'yaml'

import { root } from './presence/support.js'

interface Step {
  readonly uses?: string
  readonly run?: string
  readonly env?: Record<string, string>
}

interface Job {
  readonly steps: readonly Step[]
  readonly needs?: string[]
  readonly if?: string
  readonly environment?: string
  readonly permissions?: Record<string, string>
  readonly 'timeout-minutes': number
  readonly 'runs-on': string
  readonly strategy?: { matrix: { include: { os: string }[] } }
}

const flow = parse(readFileSync(join(root, '.github/workflows/presence-helpers.yml'), 'utf8')) as {
  readonly permissions: Record<string, string>
  readonly defaults: { run: { shell: string } }
  readonly jobs: Readonly<Record<'mac' | 'linux' | 'publish', Job>>
}
const scratch = mkdtempSync(join(tmpdir(), 'presence-check-test-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

const script = (...args: string[]) =>
  spawnSync('node', [join(root, 'scripts/presence-helper.mjs'), ...args], { encoding: 'utf8' })
const commands = (job: Job): string =>
  job.steps.flatMap((step) => (step.run === undefined ? [] : [step.run])).join('\n')

const linuxModule = join(root, 'helpers/presence/linux')
const compiled = (name: string, ...flags: string[]): string => {
  const file = join(scratch, name)
  execFileSync('go', ['build', '-ldflags=-s -w', ...flags, '-o', file, '.'], {
    cwd: linuxModule,
    env: { ...process.env, CGO_ENABLED: '1' },
  })
  return file
}

void test('AC-119: a release build passes the check, and a build with the software key fails it', () => {
  const release = compiled('release')
  const passed = script('check', release)
  assert.equal(passed.status, 0, passed.stderr)
  assert.match(passed.stdout, /^[0-9a-f]{64} {2}.*release\n$/u)
  const software = compiled('software', '-tags', 'softwarekey')
  const refused = script('check', release, software)
  assert.equal(refused.status, 1)
  assert.equal(refused.stderr, 'software is a test build with a software key.\n')
  assert.equal(refused.stdout, '', 'no sha256 is given for a set with a refused file')
})

void test('AC-119: a file with no signature, or a wrong one, is not published', () => {
  const file = compiled('unsigned')
  const refused = script('check', '--signed', file)
  assert.equal(refused.status, 1)
  assert.match(refused.stderr, /unsigned has no right signature, so it is not published/u)
  copyFileSync(join(root, 'package.json'), `${file}.sig`)
  assert.equal(script('check', '--signed', file).status, 1)
  if (process.platform === 'darwin') {
    const stage = mkdtempSync(join(scratch, 'stage-'))
    copyFileSync(file, join(stage, 'helper'))
    const pkg = join(scratch, 'unsigned.pkg')
    const place = ['--identifier', 'test.baori', '--version', '1', '--install-location', '/tmp/x']
    execFileSync('pkgbuild', ['--root', stage, ...place, pkg], { stdio: 'ignore' })
    assert.equal(script('check', pkg).status, 0)
    assert.match(script('check', '--signed', pkg).stderr, /unsigned\.pkg has no right signature/u)
  }
})

void test('AC-119: a Linux program passes only with the signature of a named signer over its own bytes', async () => {
  const { checkSigned } = (await import(join(root, 'scripts/presence/check.mjs'))) as {
    checkSigned: (file: string, signers?: string) => void
  }
  const folder = mkdtempSync(join(scratch, 'signed-'))
  const keyOf = (name: string): string => {
    const key = join(folder, name)
    execFileSync('ssh-keygen', ['-q', '-t', 'ed25519', '-N', '', '-C', name, '-f', key])
    return key
  }
  const file = join(folder, 'program')
  writeFileSync(file, 'the program')
  const own = keyOf('own')
  const signers = join(folder, 'signers')
  writeFileSync(signers, `release@baori ${readFileSync(`${own}.pub`, 'utf8')}`)
  const sign = (key: string, purpose: string): void => {
    rmSync(`${file}.sig`, { force: true })
    execFileSync('ssh-keygen', ['-Y', 'sign', '-f', key, '-n', purpose, file], { stdio: 'ignore' })
  }
  const purpose = 'baori-presence-helper'
  sign(own, purpose)
  checkSigned(file, signers)
  assert.throws(() => {
    checkSigned(file, join(folder, 'nobody'))
  }, /not published/u)
  sign(keyOf('other'), purpose)
  assert.throws(() => {
    checkSigned(file, signers)
  }, /not published/u)
  sign(own, 'another-purpose')
  assert.throws(() => {
    checkSigned(file, signers)
  }, /not published/u)
  sign(own, purpose)
  writeFileSync(file, 'other bytes')
  assert.throws(() => {
    checkSigned(file, signers)
  }, /not published/u)
})

void test('AC-119: the job of each platform fails when a helper test would be skipped there', () => {
  const proofs = { mac: 'presence-helper-mac', linux: 'presence-helper-linux' }
  for (const [name, proof] of Object.entries(proofs)) {
    const file = `test/${proof}.test.ts`
    const step = flow.jobs[name as 'mac' | 'linux'].steps.find(({ run = '' }) => run.includes(file))
    assert.deepEqual(step?.env, { BAORI_PRESENCE_REQUIRED: '1' })
  }
  const elsewhere = process.platform === 'darwin' ? proofs.linux : proofs.mac
  const env: NodeJS.ProcessEnv = { ...process.env, BAORI_PRESENCE_REQUIRED: '1' }
  delete env.NODE_TEST_CONTEXT
  const args = ['--import', 'tsx', '--test', '--test-reporter=tap', `test/${elsewhere}.test.ts`]
  const ran = spawnSync(process.execPath, args, { cwd: root, env, encoding: 'utf8' })
  assert.equal(ran.status, 1, ran.stdout)
  assert.match(ran.stdout, /^# skipped 0$/mu)
})

void test('AC-119: both systems run the same kit and check the release build', () => {
  const { mac, linux } = flow.jobs
  assert.equal(mac['runs-on'], 'macos-15')
  assert.deepEqual(
    linux.strategy?.matrix.include.map((one) => one.os),
    ['ubuntu-24.04', 'ubuntu-24.04-arm'],
  )
  assert.match(commands(mac), /test\/presence-helper-mac\.test\.ts/u)
  assert.match(commands(linux), /test\/presence-helper-linux\.test\.ts/u)
  assert.ok(linux.steps.some((step) => step.env?.BAORI_PRESENCE_REQUIRED === '1'))
  for (const job of [mac, linux]) {
    assert.match(commands(job), /presence-helper\.mjs check .*GITHUB_STEP_SUMMARY/u)
    assert.equal(job.permissions, undefined)
  }
  const text = readFileSync(join(root, '.github/workflows/presence-helpers.yml'), 'utf8')
  assert.doesNotMatch(text, /upload-artifact|id-token/u, 'no unsigned program leaves a job')
})

void test('AC-119: only a person on main publishes, and only after every signature was checked', () => {
  const { publish } = flow.jobs
  assert.deepEqual(flow.permissions, { contents: 'read' })
  assert.equal(publish.environment, 'presence-release')
  assert.deepEqual(publish.permissions, { contents: 'write' })
  assert.deepEqual(publish.needs, ['mac', 'linux'])
  assert.match(publish.if ?? '', /workflow_dispatch.*refs\/heads\/main/u)
  const said = commands(publish)
  assert.ok(said.indexOf('check --signed') > 0)
  assert.ok(said.indexOf('check --signed') < said.indexOf('gh release upload'))
  for (const job of Object.values(flow.jobs)) {
    assert.ok(job['timeout-minutes'] <= 30)
    for (const { uses } of job.steps)
      if (uses !== undefined) assert.match(uses, /^[\w./-]+@[0-9a-f]{40}$/u)
  }
})

/** Runs the publish step the way GitHub does with shell: bash, with a gh that writes down what it was asked. */
function published(files: readonly string[]): { status: number | null; asked: string } {
  const at = mkdtempSync(join(scratch, 'publish-'))
  const log = join(at, 'asked.txt')
  symlinkSync(join(root, 'scripts'), join(at, 'scripts'))
  mkdirSync(join(at, 'dist/presence'), { recursive: true })
  mkdirSync(join(at, 'bin'))
  const made = files.map((name) => `echo x > "dist/presence/${name}"`).join('; ')
  writeFileSync(
    join(at, 'bin/gh'),
    `#!/bin/sh\necho "$2" >> '${log}'\ncase $2 in view) echo true;; download) ${made};; esac\n`,
    { mode: 0o755 },
  )
  const ran = spawnSync(
    'bash',
    ['--noprofile', '--norc', '-eo', 'pipefail', '-c', commands(flow.jobs.publish)],
    {
      cwd: at,
      env: {
        ...process.env,
        PATH: `${join(at, 'bin')}:${process.env.PATH ?? ''}`,
        TAG: 'presence-v1.0.0',
        GITHUB_STEP_SUMMARY: join(at, 'summary.md'),
      },
    },
  )
  return { status: ran.status, asked: readFileSync(log, 'utf8') }
}

void test('AC-119: the publish step stops before it changes the release when a file is not signed', () => {
  assert.equal(flow.defaults.run.shell, 'bash')
  const linux = ['x64', 'arm64'].map((one) => `baori-presence-helper-linux-${one}`)
  linux.push('baori-presence-helper-1.0.0.pkg')
  for (const files of [linux, [...linux, 'other.txt']]) {
    const { status, asked } = published(files)
    assert.notEqual(status, 0)
    assert.equal(asked, 'view\ndownload\n')
  }
})

void test('AC-120: the helper module holds only its one binding, at an exact version', () => {
  const read = (cwd: string) =>
    JSON.parse(execFileSync('go', ['mod', 'edit', '-json'], { cwd, encoding: 'utf8' })) as {
      Require?: { Path: string; Version: string }[]
      Replace?: unknown
    }
  const helper = read(linuxModule)
  assert.deepEqual(helper.Require, [{ Path: 'github.com/miekg/pkcs11', Version: 'v1.1.2' }])
  assert.equal(helper.Replace ?? null, null)
  const runtime = read(join(root, 'runtime')).Require ?? []
  assert.ok(runtime.length > 0 && runtime.every((one) => !one.Path.includes('pkcs11')))
  const lint = parse(readFileSync(join(linuxModule, '.golangci.yml'), 'utf8')) as {
    linters: { settings: { depguard: { rules: Record<string, { allow: string[] }> } } }
  }
  assert.deepEqual(
    Object.values(lint.linters.settings.depguard.rules).map((rule) => rule.allow),
    [['$gostd', 'github.com/miekg/pkcs11']],
  )
  assert.match(commands(flow.jobs.linux), /go mod verify\ngo vet .*\ngolangci-lint [\s\S]*-race/u)
  const updates = readFileSync(join(root, '.github/dependabot.yml'), 'utf8')
  assert.match(updates, /package-ecosystem: gomod\n {4}directory: \/helpers\/presence\/linux\n/u)
})

void test('AC-120: the list of what is inside names the one binding and the Go it was built with', () => {
  const made = script('sbom', compiled('listed'))
  assert.equal(made.status, 0, made.stderr)
  const list = JSON.parse(made.stdout) as {
    bomFormat: string
    components: { name: string; version: string }[]
  }
  assert.equal(list.bomFormat, 'CycloneDX')
  assert.deepEqual(
    list.components.map((one) => one.name),
    ['github.com/miekg/pkcs11', 'stdlib'],
  )
  assert.match(list.components[1]?.version ?? '', /^1\.\d+\.\d+$/u)
})

void test('AC-120: the programs of the runtime build with cgo off', async () => {
  const release = (await import(join(root, 'scripts/runtime-binaries.mjs'))) as {
    buildArgs: (program: string, output: string) => string[]
    buildEnvironment: (platform: { goos: string; goarch: string }) => NodeJS.ProcessEnv
  }
  const env = release.buildEnvironment({ goos: 'linux', goarch: 'arm64' })
  assert.equal(env.CGO_ENABLED, '0')
  for (const program of ['guard', 'deploy']) {
    const file = join(scratch, program)
    execFileSync('go', release.buildArgs(program, file), { cwd: join(root, 'runtime'), env })
    const said = execFileSync('go', ['version', '-m', file], { encoding: 'utf8' })
    assert.match(said, /build\s+CGO_ENABLED=0/u)
  }
})

const s6Helper = (kept: string): string => `#!${process.execPath}
import { createHash, generateKeyPairSync, createPrivateKey, createPublicKey, sign } from 'node:crypto'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
const kept = ${JSON.stringify(kept)}
const made = () => generateKeyPairSync('ec', { namedCurve: 'P-256' }).privateKey
if (!existsSync(kept)) writeFileSync(kept, made().export({ type: 'pkcs8', format: 'pem' }))
const key = createPrivateKey(readFileSync(kept))
const spki = createPublicKey(key).export({ type: 'spki', format: 'der' })
const asked = JSON.parse(readFileSync(0, 'utf8'))
const id = 'sha256:' + createHash('sha256').update(spki).digest('hex')
const said = { ok: true, scheme: 'ecdsa-p256-sha256', key_id: id }
const signed = () => sign('sha256', Buffer.from(asked.pae_base64, 'base64'), key)
if (asked.op === 'sign') said.signature_base64 = signed().toString('base64')
else said.public_key_base64 = spki.toString('base64')
console.log(JSON.stringify(said))
`

void test('AC-119: the S6 signature is made by the presence helper and verifies in both languages', async () => {
  const s6 = (await import(join(root, 'scripts/s6-signature.mjs'))) as {
    run: (argv: string[]) => Promise<string>
  }
  const helper = join(scratch, 'helper.mjs')
  writeFileSync(helper, s6Helper(join(scratch, 's6.pem')), { mode: 0o755 })
  const on = ['--platform', 'linux', '--dir', join(scratch, 's6')]
  await s6.run(['sign', ...on, '--helper', helper])
  assert.match(await s6.run(['verify', ...on]), /verifies in TypeScript and Go/u)
  await assert.rejects(s6.run(['sign', ...on]), /--helper/u)
})
