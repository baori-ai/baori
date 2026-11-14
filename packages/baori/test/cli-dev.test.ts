import assert from 'node:assert/strict'
import { existsSync, mkdirSync, writeFileSync, readdirSync, utimesSync } from 'node:fs'
import { join } from 'node:path'
import { afterEach, test } from 'node:test'

import { devCommand, type DevFlags } from '../src/cli/dev-command.js'
import type { GuardBuild } from '../src/cli/guard-process.js'
import { BuildError } from '../src/index.js'
import { copyOf, fakeGuardBinary, gone, keep, until, type Kept } from './cli-support.js'

const copies: (() => void)[] = []
const unended = new Set<Promise<unknown>>()
afterEach(async () => {
  if (unended.size > 0) process.emit('SIGINT', 'SIGINT')
  await Promise.all([...unended])
  for (const drop of copies.splice(0)) drop()
})

interface Running {
  readonly io: Kept
  readonly ended: Promise<number | BuildError>
  readonly scratch: () => string
}

const flags: DevFlags = { port: 0 }
const lastBlockLine = '/api/approvals/<approvalId>'

function startDev(
  mode = 'serves',
  setUp: (root: string) => void = () => undefined,
  duringBuild: (root: string) => void = () => undefined,
): Running {
  const copy = copyOf('cli-shop')
  copies.push(copy.drop)
  setUp(copy.root)
  const io = keep(copy.root)
  let scratch = ''
  const build = (request: GuardBuild): Promise<string> => {
    scratch = request.scratch
    duringBuild(copy.root)
    return Promise.resolve(fakeGuardBinary(request.scratch, mode))
  }
  const ended = devCommand(flags, io, { buildGuard: build }).catch((error: unknown) => {
    assert.ok(error instanceof BuildError)
    return error
  })
  unended.add(ended)
  const settled = (): boolean => unended.delete(ended)
  ended.then(settled, settled)
  return { io, ended, scratch: () => scratch }
}

const hasLine = (io: Kept, part: string): boolean => io.lines.some((line) => line.includes(part))

async function served(mode?: string): Promise<Running & { pid: number; workerUrl: string }> {
  const dev = startDev(mode)
  await until(() => hasLine(dev.io, lastBlockLine), 'the block')
  const said = dev.io.lines.find((line) => line.includes('fake pid='))
  const [, pid, workerUrl] = /pid=(\d+) worker=(\S+)/.exec(String(said)) ?? []
  return { ...dev, pid: Number(pid), workerUrl: String(workerUrl) }
}

/** The fake host's pid: it loads app/fakes before any call's process, so its line comes first. */
async function sealedPid(dev: { io: Kept }): Promise<number> {
  await until(() => hasLine(dev.io, 'fakes-pid='), 'the fake host pid')
  const said = dev.io.lines.find((line) => line.includes('fakes-pid='))
  return Number(/fakes-pid=(\d+)/.exec(String(said))?.[1])
}

const stopSignal = (name: NodeJS.Signals): void => {
  process.emit(name, name)
}

void test('AC-3: the block prints whole, with logs prefixed and none inside it', async () => {
  const dev = await served()
  const lines = dev.io.lines
  const first = lines.indexOf('Agents:')
  const last = lines.findIndex((line) => line.includes(lastBlockLine))
  const block = lines.slice(first, last + 1)
  assert.ok(first >= 0 && last > first)
  assert.ok(
    block.every((line) => !/^(guard|worker): /.test(line)),
    block.join('\n'),
  )
  assert.ok(block.includes('  alpha (no module)'))
  assert.ok(block.includes('  beta (support)'))
  assert.ok(hasLine(dev.io, 'guard: msg="serving"'))
  assert.ok(lines.indexOf('Building the guard. The first build can take a minute.') < first)
  stopSignal('SIGINT')
  assert.equal(await dev.ended, 0)
})

for (const name of ['SIGINT', 'SIGTERM', 'SIGHUP'] as const) {
  void test(`AC-12: ${name} stops both, exits 0, and leaves no pid and no scratch folder`, async () => {
    const dev = await served()
    const sealed = await sealedPid(dev)
    stopSignal(name)
    assert.equal(await dev.ended, 0)
    assert.ok(gone(dev.pid), 'the guard')
    assert.ok(gone(sealed), 'the sealed process')
    assert.ok(!existsSync(dev.scratch()))
    assert.ok(hasLine(dev.io, 'guard: guard heard the stop'))
  })
}

void test('AC-14: a second signal during the stop leaves nothing and reads as no crash', async () => {
  const dev = await served()
  stopSignal('SIGINT')
  stopSignal('SIGINT')
  stopSignal('SIGTERM')
  assert.equal(await dev.ended, 0)
  assert.ok(gone(dev.pid))
  assert.ok(!existsSync(dev.scratch()))
})

void test('AC-15: the guard killed stops the worker and names the guard', async () => {
  const dev = await served()
  process.kill(dev.pid, 'SIGKILL')
  const ended = await dev.ended
  assert.ok(ended instanceof BuildError)
  assert.equal(ended.code, 'dev-part-died')
  assert.match(ended.message, /^The guard stopped on its own \(signal SIGKILL\)/)
  assert.ok(!existsSync(dev.scratch()))
})

void test('AC-15: a guard exiting on its own with a code names the code', async () => {
  const dev = await served()
  process.kill(dev.pid, 'SIGTERM')
  const ended = await dev.ended
  assert.ok(ended instanceof BuildError)
  assert.match(ended.message, /^The guard stopped on its own \(exit code 0\)/)
})

for (const name of ['SIGKILL', 'SIGINT'] as const) {
  void test(`AC-15: the fake host, the worker's long-lived sealed process, killed by ${name} alone stops the guard and names the worker`, async () => {
    const dev = await served()
    process.kill(await sealedPid(dev), name)
    const ended = await dev.ended
    assert.ok(ended instanceof BuildError)
    assert.match(ended.message, new RegExp(`^The worker stopped on its own \\(signal ${name}\\)`))
    assert.ok(gone(dev.pid))
    assert.ok(!existsSync(dev.scratch()))
  })
}

void test('AC-11: the fake host exiting first on a group SIGINT is a stop once dev hears it', async () => {
  const dev = await served()
  process.kill(await sealedPid(dev), 'SIGINT')
  stopSignal('SIGINT')
  assert.equal(await dev.ended, 0)
  assert.ok(gone(dev.pid))
})

void test('AC-16: a guard exiting before it serves prints no block and says its own words', async () => {
  const dev = startDev('dies')
  const ended = await dev.ended
  assert.ok(ended instanceof BuildError)
  assert.equal(ended.code, 'guard-stopped')
  assert.match(ended.message, /listen tcp: the port is taken/)
  assert.ok(!hasLine(dev.io, lastBlockLine))
  assert.ok(!existsSync(dev.scratch()))
})

void test('AC-16: a guard exiting with no words says how it ended', async () => {
  const ended = await startDev('silent').ended
  assert.ok(ended instanceof BuildError)
  assert.match(ended.message, /it ended with 4/)
})

void test('AC-16: the worker failing to start stops dev with its sentence and no block', async () => {
  const broken = startDev('serves', (root) => {
    mkdirSync(join(root, 'app/fakes'), { recursive: true })
    writeFileSync(join(root, 'app/fakes/boom.ts'), "throw new Error('no such fake')\n")
  })
  const ended = await broken.ended
  assert.ok(ended instanceof BuildError)
  assert.equal(ended.code, 'worker-start-failed')
  assert.ok(!hasLine(broken.io, lastBlockLine))
  assert.ok(!existsSync(broken.scratch()))
})

void test('FR-14: a plan landing during the guard build is noticed, as the baseline is the first build', async () => {
  const dev = startDev('serves', undefined, (root) => {
    const folder = join(root, '.baori/plans')
    const [first = ''] = readdirSync(folder)
    const later = new Date(Date.now() + 5000)
    utimesSync(join(folder, first), later, later)
  })
  await until(() => hasLine(dev.io, lastBlockLine), 'the block')
  await until(
    () => hasLine(dev.io, 'Rebuilt:') || hasLine(dev.io, 'The rebuild did not land'),
    'the landing to be noticed',
  )
  stopSignal('SIGINT')
  assert.equal(await dev.ended, 0)
})

void test('AC-17: a signal during the guard build leaves no scratch folder and exits 0', async () => {
  const copy = copyOf('cli-shop')
  copies.push(copy.drop)
  let scratch = ''
  const io = keep(copy.root)
  const ended = devCommand(flags, io, {
    buildGuard: ({ scratch: folder, signal }) => {
      scratch = folder
      stopSignal('SIGINT')
      assert.equal(signal?.aborted, true)
      return Promise.resolve('')
    },
  })
  assert.equal(await ended, 0)
  assert.ok(!existsSync(scratch))
  assert.ok(!hasLine(io, 'worker:'))
})

void test('AC-17: a build refused because of the signal still exits 0', async () => {
  const copy = copyOf('cli-shop')
  copies.push(copy.drop)
  const ended = devCommand(flags, keep(copy.root), {
    buildGuard: () => {
      stopSignal('SIGINT')
      return Promise.reject(new Error('go stopped'))
    },
  })
  assert.equal(await ended, 0)
})

void test('AC-17: a signal while the guard has not yet served stops it and exits 0', async () => {
  const dev = startDev('hangs')
  await until(() => hasLine(dev.io, 'fake guard is not serving'), 'the guard to start')
  stopSignal('SIGINT')
  assert.equal(await dev.ended, 0)
  assert.ok(!existsSync(dev.scratch()))
})

const samplesAt = (root: string): string => join(root, 'app/agents/alpha/samples.json')

for (const [name, text, words] of [
  ['bad JSON', '{not json', 'is not valid JSON'],
  ['an empty array', '[]', 'is not a non-empty array'],
  ['an object', '{}', 'is not a non-empty array'],
] as const) {
  void test(`AC-28: samples.json with ${name} stops dev before any process starts`, async () => {
    const dev = startDev('serves', (root) => {
      writeFileSync(samplesAt(root), text)
    })
    const ended = await dev.ended
    assert.ok(ended instanceof BuildError)
    assert.equal(ended.code, 'bad-samples')
    assert.ok(ended.message.includes(`app/agents/alpha/samples.json ${words}`))
    assert.equal(dev.scratch(), '')
    assert.ok(!hasLine(dev.io, 'Building the guard'))
  })
}

void test('AC-28: the first agent with a sample is the printed one, and a bad sample does not stop dev', async () => {
  const dev = startDev('serves', (root) => {
    writeFileSync(
      join(root, 'app/support/agents/beta/samples.json'),
      '[{"wrong":true},{"second":1}]',
    )
  })
  await until(() => hasLine(dev.io, lastBlockLine), 'the block')
  assert.ok(hasLine(dev.io, `{"agent":"beta","input":{"wrong":true}}`))
  stopSignal('SIGINT')
  assert.equal(await dev.ended, 0)
})

void test('AC-28: a project with no samples names the first agent with a marked spot', async () => {
  const dev = await served()
  assert.ok(hasLine(dev.io, `{"agent":"alpha","input":<input>}`))
  stopSignal('SIGINT')
  assert.equal(await dev.ended, 0)
})

void test('dev stops on a build error before anything starts', async () => {
  const dev = startDev('serves', (root) => {
    writeFileSync(join(root, 'app/agents/alpha/agent.yaml'), 'name: alpha\n')
  })
  const ended = await dev.ended
  assert.ok(ended instanceof BuildError)
  assert.equal(dev.scratch(), '')
})

void test('AC-15: on fakes with a key unset, dev prints the doctor table as information and keeps running', async () => {
  const config =
    "import { defineConnections, env } from '../../../../src/index.js'\n\n" +
    'export const c = defineConnections({\n' +
    "  probe: { driver: 'http', hosts: ['api.probe.example'], token: env('DOCTOR_PROBE_KEY') },\n" +
    '})\n'
  const dev = startDev('serves', (root) => {
    mkdirSync(join(root, 'config'))
    writeFileSync(join(root, 'config/connections.ts'), config)
  })
  await until(() => hasLine(dev.io, lastBlockLine), 'the block')
  const lines = dev.io.lines
  const head = lines.indexOf(
    'Connections, for information only: this runs on fakes, so a grey row stops nothing.',
  )
  assert.ok(head >= 0 && head < lines.indexOf('Agents:'), lines.join('\n'))
  assert.equal(lines[head + 1], '○ grey  probe (http, not granted): DOCTOR_PROBE_KEY not set')
  stopSignal('SIGINT')
  assert.equal(await dev.ended, 0)
})
