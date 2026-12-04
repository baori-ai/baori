import assert from 'node:assert/strict'
import { spawn, spawnSync } from 'node:child_process'
import {
  chmodSync,
  existsSync,
  mkdtempSync,
  readFileSync,
  realpathSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { after, test } from 'node:test'

import { addressIn, buildGuard, startGuardProcess } from '../src/cli/guard-process.js'
import { viewBundle } from '../src/cli/dev/view-bundle.js'
import { main } from '../src/cli/main.js'
import { supervise, stopInOrder, type Part } from '../src/cli/dev/supervise.js'
import { watchSignals } from '../src/cli/dev/signals.js'
import { BuildError } from '../src/index.js'
import { copyOf, fakeGuardBinary, gone, keep, until } from './cli-support.js'

const scratches: string[] = []
const scratch = (): string => {
  const folder = realpathSync(mkdtempSync(join(tmpdir(), 'baori-guard-test-')))
  scratches.push(folder)
  return folder
}
after(() => {
  for (const folder of scratches) rmSync(folder, { recursive: true, force: true })
})

/** PATH holding one fake go and nothing else of use, for the length of one test. */
function fakeGo(script: string): () => void {
  const folder = scratch()
  writeFileSync(join(folder, 'go'), `#!/bin/sh\n${script}\n`)
  chmodSync(join(folder, 'go'), 0o755)
  const path = process.env.PATH
  process.env.PATH = `${folder}:/bin:/usr/bin`
  return () => {
    process.env.PATH = path
  }
}

const codeOf = async (work: Promise<unknown>): Promise<string> => {
  try {
    await work
  } catch (error) {
    assert.ok(error instanceof BuildError, String(error))
    return error.code
  }
  return 'no error'
}

void test('AC-16: Go absent is its own sentence, through the whole command', async () => {
  const path = process.env.PATH
  process.env.PATH = scratch()
  const copy = copyOf('cli-shop')
  const io = keep(copy.root)
  assert.equal(await main(['dev'], io), 1)
  process.env.PATH = path
  copy.drop()
  assert.match(String(io.errors[0]), /go is not on your PATH/)
  assert.ok(!io.lines.some((line) => line.includes('Agents:')))
})

void test('AC-16: the runtime folder absent is its own sentence', async () => {
  const code = await codeOf(buildGuard({ scratch: scratch(), runtimeFolder: scratch() }))
  assert.equal(code, 'runtime-missing')
})

const lookAlikes: readonly [string, string][] = [
  ['another module', 'module example.com/shop/runtime\n\ngo 1.26\n'],
  ['a longer name', 'module github.com/baori-ai/baori/runtime2\n'],
  ['a module below it', 'module github.com/baori-ai/baori/runtime/tools\n'],
  ['the name only in a comment', '// module github.com/baori-ai/baori/runtime\nmodule shop\n'],
]

for (const [name, text] of lookAlikes) {
  void test(`AC-16: a project's runtime folder with ${name} is runtime-missing, and go never runs`, async () => {
    const folder = scratch()
    writeFileSync(join(folder, 'go.mod'), text)
    const ran = join(scratch(), 'ran')
    const restore = fakeGo(`touch "${ran}"`)
    const code = await codeOf(buildGuard({ scratch: scratch(), runtimeFolder: folder }))
    restore()
    assert.equal(code, 'runtime-missing')
    assert.ok(!existsSync(ran))
  })
}

void test('a go build that fails says what go said', async () => {
  const restore = fakeGo('echo "broken package" >&2; exit 1')
  const failing = buildGuard({ scratch: scratch() })
  await assert.rejects(failing, /broken package/)
  restore()
})

void test('the guard builds with its binary in the scratch folder and go temp inside it', async () => {
  const folder = scratch()
  const seen = join(folder, 'seen')
  const restore = fakeGo(`pwd > "${seen}"; echo "$GOTMPDIR" >> "${seen}"; echo "$@" >> "${seen}"`)
  const binary = await buildGuard({ scratch: folder })
  restore()
  assert.equal(binary, join(folder, 'guard'))
  const [cwd, temp, args] = readFileSync(seen, 'utf8').trim().split('\n')
  assert.match(String(cwd), /\/runtime$/)
  assert.equal(temp, folder)
  assert.equal(args, `build -o ${binary} ./cmd/guard`)
})

void test('AC-17: a signal ends go and every process in its group', async () => {
  const folder = scratch()
  const pids = join(folder, 'pids')
  const restore = fakeGo(`sleep 600 & echo "$$ $!" > "${pids}"; wait`)
  const stopping = new AbortController()
  const building = buildGuard({ scratch: folder, signal: stopping.signal })
  await until(() => existsSync(pids) && readFileSync(pids, 'utf8').includes('\n'), 'go to start')
  const started = readFileSync(pids, 'utf8').trim().split(' ').map(Number)
  stopping.abort()
  await assert.rejects(building)
  restore()
  await until(() => started.every(gone), 'the group to go')
})

void test('the guard is told loopback and fakes, and never --allow-remote', async () => {
  const folder = scratch()
  const seen = join(folder, 'args')
  const file = join(folder, 'tells')
  writeFileSync(
    file,
    `#!/bin/sh\necho "$@" > "${seen}"\necho addr=127.0.0.1:1 >&2\nexec sleep 600\n`,
  )
  chmodSync(file, 0o755)
  const logs: string[] = []
  const guard = await startGuardProcess({
    binary: file,
    port: 4242,
    plans: '/plans',
    entries: '/e.json',
    keys: '/k.json',
    connections: '/c.json',
    tools: '/t.json',
    store: '/s.db',
    storeConfig: '/store.json',
    worker: 'http://w',
    onLog: (line) => logs.push(line),
  })
  assert.equal(guard.url, 'http://127.0.0.1:1')
  await until(() => existsSync(seen), 'the arguments')
  assert.equal(
    readFileSync(seen, 'utf8').trim(),
    `serve --mode fakes --addr 127.0.0.1:4242 --dev --plans /plans --entries /e.json --keys /k.json --connections /c.json --tools /t.json --worker http://w --store /s.db --store-config /store.json --parent-pid ${String(process.pid)}`,
  )
  await guard.stop()
  await guard.stop()
  assert.deepEqual(logs, ['addr=127.0.0.1:1'])
})

// @obligation AC-308
void test('AC-308: dev starts the guard with an open stdin pipe and --parent-pid naming itself', async () => {
  const folder = scratch()
  const seen = join(folder, 'seen')
  const file = join(folder, 'watches')
  writeFileSync(
    file,
    `#!/bin/sh\nif [ -p /dev/stdin ] || [ -S /dev/stdin ]; then echo pipe; else echo nopipe; fi > "${seen}"\necho "$@" >> "${seen}"\necho addr=127.0.0.1:1 >&2\nexec sleep 600\n`,
  )
  chmodSync(file, 0o755)
  const guard = await startGuardProcess({
    binary: file,
    port: 1,
    plans: '/p',
    entries: '/e',
    keys: '/k',
    connections: '/c',
    tools: '/t',
    store: '/s',
    storeConfig: '/sc',
    worker: 'http://w',
    onLog: () => undefined,
  })
  await until(() => existsSync(seen) && readFileSync(seen, 'utf8').includes('--parent-pid'), 'args')
  const [pipe, args] = readFileSync(seen, 'utf8').trim().split('\n')
  assert.equal(pipe, 'pipe')
  assert.ok(String(args).endsWith(`--parent-pid ${String(process.pid)}`))
  await guard.stop()
  const main = fileURLToPath(
    new URL('../../../runtime/cmd/guard/parentwatch/parentwatch.go', import.meta.url),
  )
  assert.match(readFileSync(main, 'utf8'), /--parent-pid/u)
})

void test('a binary that cannot start is a stated stop', async () => {
  const code = await codeOf(
    startGuardProcess({
      binary: join(scratch(), 'nothing-here'),
      port: 0,
      plans: '/p',
      entries: '/e.json',
      keys: '/k.json',
      connections: '/c.json',
      tools: '/t.json',
      store: '/s.db',
      storeConfig: '/store.json',
      worker: 'http://w',
      onLog: () => undefined,
    }),
  )
  assert.equal(code, 'guard-stopped')
})

void test('the address is read from one line of the log', () => {
  assert.equal(addressIn('msg="serving" addr=127.0.0.1:99 mode=fakes'), '127.0.0.1:99')
  assert.equal(addressIn('nothing here'), undefined)
})

function childPart(name: Part['name'], order: string[]): Part {
  const child = spawn(process.execPath, ['-e', 'process.stdin.resume()'], {
    stdio: ['pipe', 'ignore', 'ignore'],
  })
  const exited = new Promise<{ code: number | null; signal: NodeJS.Signals | null }>((resolve) => {
    child.once('exit', (code, signal) => {
      order.push(name)
      resolve({ code, signal })
    })
  })
  return {
    name,
    exited,
    stop: async () => {
      child.kill('SIGTERM')
      await exited
    },
  }
}

void test('AC-13: the supervisor stops real children worker then guard', async () => {
  const order: string[] = []
  await stopInOrder(childPart('worker', order), childPart('guard', order))
  assert.deepEqual(order, ['worker', 'guard'])
})

void test('AC-13: a signal through the supervisor stops them in the same order', async () => {
  const order: string[] = []
  const signals = watchSignals()
  const ending = supervise(childPart('worker', order), childPart('guard', order), signals)
  process.emit('SIGINT', 'SIGINT')
  assert.equal(await ending, 0)
  signals.dispose()
  assert.deepEqual(order, ['worker', 'guard'])
})

void test('fake guard binaries are executable real processes', () => {
  const file = fakeGuardBinary(scratch(), 'silent')
  assert.equal(spawnSync(file).status, 4)
})

void test('AC-17: the bundle folder resolves through the view package, and a failure gives none', () => {
  assert.match(viewBundle() ?? '', /packages\/view\/static$/)
  assert.equal(
    viewBundle(() => {
      throw new Error('not installed')
    }),
    undefined,
  )
})

void test('AC-17: the guard is handed the view and the samples folders when they are given', async () => {
  const folder = scratch()
  const seen = join(folder, 'seen')
  const file = join(folder, 'tells')
  writeFileSync(
    file,
    `#!/bin/sh\necho "$@" > "${seen}"\necho addr=127.0.0.1:1 >&2\nexec sleep 600\n`,
  )
  chmodSync(file, 0o755)
  const guard = await startGuardProcess({
    binary: file,
    port: 4242,
    plans: '/plans',
    entries: '/e.json',
    keys: '/k.json',
    connections: '/c.json',
    tools: '/t.json',
    store: '/s.db',
    storeConfig: '/store.json',
    worker: 'http://w',
    view: '/view',
    samples: '/samples',
    onLog: () => undefined,
  })
  await until(() => existsSync(seen), 'the arguments')
  assert.match(readFileSync(seen, 'utf8'), /--view \/view --samples \/samples/)
  await guard.stop()
})

void test('AC-6: the buildGuard seam passes the testclock tag to go, and only when asked', async () => {
  const folder = scratch()
  const seen = join(folder, 'seen')
  const restore = fakeGo(`echo "$@" > "${seen}"`)
  const binary = await buildGuard({ scratch: folder, tags: ['testclock'] })
  restore()
  assert.equal(readFileSync(seen, 'utf8').trim(), `build -tags testclock -o ${binary} ./cmd/guard`)
})
