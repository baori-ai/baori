import assert from 'node:assert/strict'
import {
  chmodSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  realpathSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { createServer, type AddressInfo } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { afterEach, test } from 'node:test'

import { isGone, startDev, stopLeftovers, type Dev } from './cli-harness.js'
import { outsideProject, repoProject } from './cli-projects.js'

afterEach(stopLeftovers)

const scratchFolder = (prefix: string): string => realpathSync(mkdtempSync(join(tmpdir(), prefix)))

/** A PATH whose go is the given script. */
function pathWithGo(script: string): { env: NodeJS.ProcessEnv; folder: string } {
  const folder = scratchFolder('baori-go-')
  writeFileSync(join(folder, 'go'), `#!/bin/sh\n${script}\n`)
  chmodSync(join(folder, 'go'), 0o755)
  return { folder, env: { ...process.env, PATH: `${folder}:${String(process.env.PATH)}` } }
}

async function expectRefused(dev: Dev, sentence: RegExp): Promise<void> {
  assert.deepEqual(await dev.ended, { code: 1, signal: null })
  const lines = dev.lines()
  assert.ok(
    lines.some((line) => sentence.test(line)),
    lines.join('\n'),
  )
  assert.ok(!lines.includes('Agents:'))
}

void test('AC-16: Go absent stops dev with its sentence', async () => {
  const empty = scratchFolder('baori-nogo-')
  const dev = startDev({ env: { ...process.env, PATH: empty } })
  await expectRefused(dev, /go is not on your PATH/)
  rmSync(empty, { recursive: true, force: true })
})

void test('AC-16: the runtime folder absent stops dev with its sentence', async () => {
  const project = outsideProject()
  const dev = startDev({ cwd: project.root, binary: project.bin })
  await expectRefused(dev, /that folder is not beside this package/)
  project.drop()
})

void test("AC-16: a port taken with the worker up says the guard's own sentence", async () => {
  const holder = createServer()
  await new Promise<void>((resolve) => holder.listen(0, '127.0.0.1', resolve))
  const { port } = holder.address() as AddressInfo
  const dev = startDev({ args: ['--port', String(port)] })
  await expectRefused(dev, /^The guard stopped before it was serving: .*address already in use/)
  holder.close()
})

void test('AC-16: a guard exiting before it serves stops dev with what it said', async () => {
  const { env, folder } = pathWithGo(
    'while [ "$1" != "-o" ]; do shift; done; printf \'#!/bin/sh\\necho nope >&2\\nexit 3\\n\' > "$2"; chmod +x "$2"',
  )
  const dev = startDev({ env })
  await expectRefused(dev, /^The guard stopped before it was serving: nope/)
  rmSync(folder, { recursive: true, force: true })
})

void test('AC-16: the worker failing to start stops dev with its sentence and leaves nothing', async () => {
  const project = repoProject()
  mkdirSync(join(project.root, 'app/fakes'))
  writeFileSync(join(project.root, 'app/fakes/boom.ts'), "throw new Error('no such fake')\n")
  const dev = startDev({ cwd: project.root })
  await expectRefused(dev, /^The worker's sealed process could not start/)
  project.drop()
})

void test('AC-17: a SIGINT during go build leaves no process and no scratch folder, and exits 0', async () => {
  const folder = scratchFolder('baori-go-record-')
  const record = join(folder, 'record')
  const { env, folder: goFolder } = pathWithGo(
    `sleep 600 & echo "$$ $! $GOTMPDIR" > "${record}.tmp"; mv "${record}.tmp" "${record}"; wait`,
  )
  const dev = startDev({ env })
  await dev.waitFor('Building the guard')
  while (!existsSync(record)) await new Promise((resolve) => setImmediate(resolve))
  const [go = '', sleeper = '', scratch = ''] = readFileSync(record, 'utf8').trim().split(' ')
  dev.child.kill('SIGINT')
  assert.deepEqual(await dev.ended, { code: 0, signal: null })
  while (![go, sleeper].every((pid) => isGone(Number(pid)))) {
    await new Promise((resolve) => setImmediate(resolve))
  }
  assert.ok(!existsSync(scratch), scratch)
  rmSync(folder, { recursive: true, force: true })
  rmSync(goFolder, { recursive: true, force: true })
})
