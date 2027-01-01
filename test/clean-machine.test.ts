// The parts of the clean-machine check (scripts/clean-machine), each on its own: the registry and what the real npm
// installs from it, on a small release made here, and how it drives a baori dev, on a small stand-in for it. The whole
// check on the real tarballs is the clean-machine check of scripts/checks/stages.mjs; test/release-jobs.test.ts
// holds that wiring, and test/clean-machine-drop.test.ts sees the check fail.
import assert from 'node:assert/strict'
import {
  chmodSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { execFileSync } from 'node:child_process'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

const load = async (file: string): Promise<unknown> =>
  import(new URL(`../scripts/${file}`, import.meta.url).href)

interface Machine {
  readonly work: string
  readonly env: Readonly<Record<string, string>>
  readonly run: (command: string, cwd?: string) => Promise<{ code: number; said: string }>
  readonly pass: (command: string, cwd?: string) => Promise<string>
  readonly goRan: () => boolean
}

interface Dev {
  readonly text: () => string
  readonly kill: () => void
}

const { tarball } = (await load('contract-pack/tarball.mjs')) as {
  tarball: (dir: string) => Uint8Array
}
const { serveRelease, integrityOf } = (await load('clean-machine/registry.mjs')) as {
  serveRelease: (
    tarballs: readonly Uint8Array[],
  ) => Promise<{ address: string; asked: string[]; close: () => void }>
  integrityOf: (bytes: Uint8Array) => string
}
const { machineAt, refuseTools } = (await load('clean-machine/machine.mjs')) as {
  machineAt: (at: { work: string; registry?: string }) => Machine
  refuseTools: (tools: readonly string[]) => Promise<void>
}
const { startDev, playRun, stopDev } = (await load('clean-machine/dev.mjs')) as {
  startDev: (machine: Machine, project: { app: string; command: string }) => Promise<Dev>
  playRun: (machine: Machine, dev: Dev, app: string) => Promise<string>
  stopDev: (machine: Machine, dev: Dev) => Promise<void>
}

const scratch = mkdtempSync(join(tmpdir(), 'baori-clean-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

const here = `${process.platform}-${process.arch}`
const PLATFORMS = ['darwin-arm64', 'darwin-x64', 'linux-arm64', 'linux-x64']

/** A small release: a baori with exact pins, the contract, the signer and four runtime packages. */
const release = (): Map<string, Uint8Array> => {
  const pin = (names: readonly string[]) =>
    Object.fromEntries(names.map((name) => [`@baori/${name}`, '0.1.2']))
  const manifests = [
    {
      name: 'baori',
      dependencies: pin(['contract', 'signer']),
      optionalDependencies: pin(PLATFORMS.map((one) => `runtime-${one}`)),
    },
    { name: '@baori/contract' },
    { name: '@baori/signer' },
    ...PLATFORMS.map((one) => {
      const [os, cpu] = one.split('-')
      return { name: `@baori/runtime-${one}`, os: [os], cpu: [cpu] }
    }),
  ]
  return new Map(
    manifests.map((manifest) => {
      const folder = mkdtempSync(join(scratch, 'package-'))
      writeFileSync(
        join(folder, 'package.json'),
        JSON.stringify({ ...manifest, version: '0.1.2', files: [] }),
      )
      return [manifest.name, tarball(folder)]
    }),
  )
}

const PACKED = release()

/** An empty project on a new machine whose registry holds the small release, less the dropped name. */
const onMachine = async (
  body: (machine: Machine, asked: readonly string[]) => Promise<void>,
  dropped?: string,
): Promise<void> => {
  const registry = await serveRelease(
    [...PACKED].filter(([name]) => name !== dropped).map(([, bytes]) => bytes),
  )
  try {
    const work = mkdtempSync(join(scratch, 'machine-'))
    const machine = machineAt({ work, registry: registry.address })
    writeFileSync(join(machine.work, 'package.json'), '{"name":"app","private":true}')
    await body(machine, registry.asked)
  } finally {
    registry.close()
  }
}

const lockOf = (machine: Machine): Record<string, { version: string; integrity: string }> =>
  (
    JSON.parse(readFileSync(join(machine.work, 'package-lock.json'), 'utf8')) as {
      packages: Record<string, { version: string; integrity: string }>
    }
  ).packages

const runtimes = (machine: Machine): string[] =>
  readdirSync(join(machine.work, 'node_modules/@baori')).filter((name) =>
    name.startsWith('runtime-'),
  )

void test('AC-5 AC-30 AC-68: the own versions of a release are installed, byte for byte, with one runtime package', async () => {
  await onMachine(async (machine) => {
    await machine.pass('npm view @baori/signer@99.0.0 version')
    await machine.pass('npm install baori@0.1.2')
    const locked = lockOf(machine)
    for (const [name, bytes] of PACKED) {
      const one = locked[`node_modules/${name}`]
      assert.equal(one?.version, '0.1.2', name)
      assert.equal(one.integrity, integrityOf(bytes), name)
    }
    assert.deepEqual(runtimes(machine), [`runtime-${here}`])
  })
})

void test('AC-69: a missing held package is a 404 of this registry, and npm is asked for no Baori name', async () => {
  await onMachine(async (machine, asked) => {
    const { code, said } = await machine.run('npm install baori@0.1.2')
    assert.notEqual(code, 0)
    assert.match(said, /E404[\s\S]*@baori(\/|%2f)contract/)
    assert.deepEqual(asked, [])
  }, '@baori/contract')
})

void test('AC-100: a lockfile made for the other system installs this system with npm ci', async () => {
  await onMachine(async (machine) => {
    const other = process.platform === 'darwin' ? 'linux' : 'darwin'
    await machine.pass(`npm install baori@0.1.2 --os=${other} --cpu=arm64`)
    assert.deepEqual(runtimes(machine), [`runtime-${other}-arm64`])
    rmSync(join(machine.work, 'node_modules'), { recursive: true })
    await machine.pass('npm ci')
    assert.deepEqual(runtimes(machine), [`runtime-${here}`])
  })
})

void test('AC-102: outside the table, or with its runtime package missing, the install itself still passes', async () => {
  await onMachine(async (machine) => {
    await machine.pass('npm install baori@0.1.2 --os=win32 --cpu=x64')
    assert.deepEqual(runtimes(machine), [])
  })
  await onMachine(async (machine) => {
    await machine.pass('npm install baori@0.1.2')
    assert.deepEqual(runtimes(machine), [])
  }, `@baori/runtime-${here}`)
})

void test('AC-67: a tool the machine should not have fails the check, and a use of go is on record', async () => {
  await assert.rejects(refuseTools(['node']), /not clean: node is at/)
  await refuseTools(['no-such-tool-at-all'])
  const machine = machineAt({ work: mkdtempSync(join(scratch, 'machine-')) })
  assert.equal(machine.goRan(), false)
  const { code } = await machine.run('go build ./...')
  assert.equal(code, 1)
  assert.equal(machine.goRan(), true)
})

void test('AC-24: npm on the clean machine trusts the extra CA the check was given, and has none when it was not', (t) => {
  const given = process.env.NODE_EXTRA_CA_CERTS
  t.after(() => {
    if (given === undefined) delete process.env.NODE_EXTRA_CA_CERTS
    else process.env.NODE_EXTRA_CA_CERTS = given
  })
  const envNow = () => machineAt({ work: mkdtempSync(join(scratch, 'machine-')) }).env
  process.env.NODE_EXTRA_CA_CERTS = '/extra-ca.pem'
  assert.equal(envNow().NODE_EXTRA_CA_CERTS, '/extra-ca.pem')
  delete process.env.NODE_EXTRA_CA_CERTS
  assert.equal('NODE_EXTRA_CA_CERTS' in envNow(), false)
})

/** A stand-in for baori dev: it prints the banner, serves the View and one run, holds a child and stops as told. */
const standIn = (asked: { status: string; exit: number }): string => `
import { createServer } from 'node:http'
import { spawn } from 'node:child_process'
const child = spawn('sleep', ['300'], { stdio: 'ignore', detached: true })
const server = createServer((request, response) => {
  if (request.url === '/') return response.end('view')
  if (request.method === 'POST') return response.end('{"runId":"run_1"}')
  response.end(JSON.stringify({ run: { status: '${asked.status}' } }))
})
server.listen(0, '127.0.0.1', () => {
  const at = 'http://127.0.0.1:' + server.address().port
  console.log('View: ' + at + '/')
  console.log('Run API: ' + at + '/api/runs')
  console.log('Start a run on fakes:')
  console.log("  curl -sS -X POST '" + at + "/api/runs'")
  console.log("  curl -sS -X POST '" + at + "/api/approvals/<approvalId>'")
})
process.on('SIGINT', () => {
  child.once('exit', () => process.exit(${String(asked.exit)}))
  child.kill('SIGKILL')
})
`

const withStandIn = async (
  asked: Partial<Parameters<typeof standIn>[0]>,
  body: (machine: Machine, dev: Dev) => Promise<void>,
): Promise<void> => {
  const machine = machineAt({ work: mkdtempSync(join(scratch, 'machine-')) })
  const file = join(machine.work, 'dev.mjs')
  writeFileSync(file, standIn({ status: 'completed', exit: 0, ...asked }))
  const dev = await startDev(machine, { app: machine.work, command: `node ${file}` })
  try {
    await body(machine, dev)
  } finally {
    dev.kill()
  }
}

void test('AC-64 AC-65: it opens the View, plays the printed curl line to a completed run and stops dev cleanly', async () => {
  await withStandIn({}, async (machine, dev) => {
    assert.equal(await playRun(machine, dev, machine.work), 'run_1')
    await stopDev(machine, dev)
  })
})

void test('AC-65: a dev that Ctrl+C ends with another code, or that leaves a scratch folder, fails the check', async () => {
  await withStandIn({ exit: 3 }, async (machine, dev) => {
    await assert.rejects(stopDev(machine, dev), /Ctrl\+C ended baori dev with 3/)
  })
  await withStandIn({}, async (machine, dev) => {
    mkdirSync(join(machine.work, 'tmp/baori-dev-left'))
    await assert.rejects(stopDev(machine, dev), /left the scratch folder baori-dev-left/)
  })
})

void test('AC-66: the start check of one platform reads the refusal of both programs from the packed tarball', async () => {
  const folder = join(mkdtempSync(join(scratch, 'start-')), 'package')
  mkdirSync(folder)
  for (const [file, text] of [
    ['guard', 'guard: name a command'],
    ['deploy', '{"ok":false}'],
  ] as const) {
    writeFileSync(join(folder, file), `#!/bin/sh\necho '${text}'\nexit 2\n`)
    chmodSync(join(folder, file), 0o755)
  }
  const out = mkdtempSync(join(scratch, 'out-'))
  execFileSync('tar', ['-czf', join(out, 'one.tgz'), '-C', join(folder, '..'), 'package'])
  const packages = [{ name: `@baori/runtime-${here}`, file: 'one.tgz' }]
  writeFileSync(join(out, 'release.json'), JSON.stringify({ version: '0.1.2', packages }))
  const machine = machineAt({ work: mkdtempSync(join(scratch, 'machine-')) })
  const script = join(import.meta.dirname, '../scripts/clean-machine/start.mjs')
  const start = `'${process.execPath}' '${script}' --tarballs '${out}' --platform`
  assert.match(await machine.pass(`${start} ${here}`), /guard started[\s\S]*deploy started/)
  assert.equal((await machine.run(`${start} plan9-x64`)).code, 1)
})
