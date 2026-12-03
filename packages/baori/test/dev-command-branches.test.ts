import assert from 'node:assert/strict'
import { chmodSync, existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { afterEach, test } from 'node:test'

import {
  grantedTools,
  guardTools,
  printLiveTools,
  toolRows,
} from '../src/cli/doctor/doctor-tools.js'
import { devCommand, type DevSeams } from '../src/cli/dev-command.js'
import { copyOf, fakeGuardBinary, keep, until, type Kept } from './cli-support.js'

// @obligation AC-20 AC-27

const copies: (() => void)[] = []
afterEach(() => {
  for (const drop of copies.splice(0)) drop()
})

const stopSignal = (): void => {
  process.emit('SIGINT', 'SIGINT')
}

interface Saw {
  scratch: string
  builds: number
}

function seamsOf(saw: Saw): DevSeams {
  return {
    buildGuard: (request) => {
      Object.assign(saw, { builds: saw.builds + 1, scratch: request.scratch })
      return Promise.resolve(fakeGuardBinary(request.scratch, 'serves'))
    },
  }
}

void test('AC-27: dev --live on a project with no models file is refused before the guard is built', async () => {
  const copy = copyOf('cli-shop')
  copies.push(copy.drop)
  const saw = { scratch: '', builds: 0 }
  await assert.rejects(
    devCommand({ port: 0, live: true }, keep(copy.root), seamsOf(saw)),
    /baori dev --live found no \.baori\/models\.json\. Add config\/models\.ts/u,
  )
  assert.equal(saw.builds, 0)
})

void test('AC-27: a signal heard while the plans print stops dev with 0 before the guard is built', async () => {
  const copy = copyOf('cli-shop')
  copies.push(copy.drop)
  const io = keep(copy.root)
  const saw = { scratch: '', builds: 0 }
  const quiet = {
    ...io,
    out: (line: string) => {
      io.out(line)
      stopSignal()
    },
  }
  assert.equal(await devCommand({ port: 0 }, quiet, seamsOf(saw)), 0)
  assert.equal(saw.builds, 0)
  assert.ok(!io.lines.includes('Building the guard. The first build can take a minute.'))
})

void test('AC-27: a signal heard while the guard comes up stops dev with 0 and leaves no scratch folder', async () => {
  const copy = copyOf('cli-shop')
  copies.push(copy.drop)
  const io = keep(copy.root)
  const saw = { scratch: '', builds: 0 }
  const listening = {
    ...io,
    out: (line: string) => {
      io.out(line)
      if (line.startsWith('guard: ')) stopSignal()
    },
  }
  assert.equal(await devCommand({ port: 0 }, listening, seamsOf(saw)), 0)
  assert.equal(saw.builds, 1)
  assert.ok(!existsSync(saw.scratch))
  assert.ok(!io.lines.some((line) => line.includes('/api/approvals/<approvalId>')))
})

const models =
  "import { defineModels } from '../../../../src/index.js'\n\n" +
  'export const models = defineModels({\n' +
  "  cheap: [{ model: 'anthropic:claude-haiku-4-5-20251001', price: { in: 0.95, out: 4.6, currency: 'EUR' } }],\n" +
  '})\n'
const connections =
  "import { defineConnections, env } from '../../../../src/index.js'\n\n" +
  'export const c = defineConnections({\n' +
  "  anthropic: { driver: 'anthropic', key: env('ANTHROPIC_API_KEY') },\n" +
  '})\n'

function withModels(root: string): void {
  mkdirSync(join(root, 'config'), { recursive: true })
  writeFileSync(join(root, 'config/models.ts'), models)
  writeFileSync(join(root, 'config/connections.ts'), connections)
  const pack = join(root, 'node_modules/@baori/model-anthropic')
  mkdirSync(pack, { recursive: true })
  const block = (
    JSON.parse(
      readFileSync(join(import.meta.dirname, '../../model-anthropic/package.json'), 'utf8'),
    ) as { baori: unknown }
  ).baori
  writeFileSync(
    join(pack, 'package.json'),
    JSON.stringify({ name: '@baori/model-anthropic', baori: block }),
  )
  writeFileSync(join(pack, 'index.js'), 'export {}\n')
  writeFileSync(
    join(root, 'package.json'),
    JSON.stringify({
      name: 'cli-shop',
      private: true,
      type: 'module',
      dependencies: { '@baori/model-anthropic': '*' },
    }),
  )
}

const hasLine = (io: Kept, part: string): boolean => io.lines.some((line) => line.includes(part))

void test('AC-27: dev --live with a green model connection says the models are live, and serves', async () => {
  const copy = copyOf('cli-shop')
  copies.push(copy.drop)
  withModels(copy.root)
  process.env.ANTHROPIC_API_KEY = 'fake-model-key-for-the-test'
  try {
    const io = keep(copy.root)
    let done = false
    const ended = devCommand({ port: 0, live: true }, io, seamsOf({ scratch: '', builds: 0 }))
      .catch((error: unknown) => error)
      .finally(() => {
        done = true
      })
    await until(() => done || hasLine(io, '/api/approvals/<approvalId>'), 'the block')
    assert.ok(hasLine(io, 'Models are live: AI steps spend real tokens. Tools stay on fakes.'))
    stopSignal()
    assert.equal(await ended, 0)
  } finally {
    Reflect.deleteProperty(process.env, 'ANTHROPIC_API_KEY')
  }
})

const answerOf = (
  tools: { tool: string; live: boolean; hosts?: string[]; refused?: string }[],
) => ({
  tools,
})

void test('AC-27: the tool rows say each live tool with its hosts and each refused tool with its reason or the fallback', () => {
  assert.deepEqual(
    toolRows(
      answerOf([
        { tool: 'shop/read', live: true, hosts: ['a.example', 'b.example'] },
        { tool: 'shop/open', live: true },
        { tool: 'pay/refund', live: false, refused: 'it writes' },
        { tool: 'pay/other', live: false },
      ]),
    ),
    [
      'Tools, as the guard calls them in a live run:',
      '● live-callable  shop/read (reaches a.example, b.example)',
      '● live-callable  shop/open (reaches )',
      '○ not live-callable  pay/refund: it writes',
      '○ not live-callable  pay/other: the guard gave no reason',
    ],
  )
  assert.deepEqual(toolRows(answerOf([])), [])
  assert.deepEqual(toolRows({ tools: [], unread: 'it broke' }), [
    'Tools, as the guard calls them in a live run:',
    '○ not read  guard tools could not say: it broke',
  ])
})

void test('AC-27: only the tools of granted connections are kept', () => {
  const kept = grantedTools(
    answerOf([
      { tool: 'shop/read', live: true },
      { tool: 'pay/refund', live: false },
      { tool: 'bare', live: true },
    ]),
    new Set(['shop', 'bare']),
  )
  assert.deepEqual(
    kept.tools.map((one) => one.tool),
    ['shop/read', 'bare'],
  )
})

function binaryThat(root: string, script: string): string {
  const file = join(root, 'tools-guard')
  writeFileSync(file, `#!/bin/sh\n${script}\n`)
  chmodSync(file, 0o755)
  return file
}

void test('AC-27: the guard tools answer is read from its JSON, or says its first stderr line, or its status', () => {
  const copy = copyOf('cli-shop')
  copies.push(copy.drop)
  const good = binaryThat(
    copy.root,
    `echo '{"tools":[{"tool":"shop/read","live":true,"hosts":["a.example"]}]}'`,
  )
  assert.equal(guardTools(copy.root, good).tools[0]?.tool, 'shop/read')
  const loud = binaryThat(copy.root, 'echo "first words" >&2; echo more >&2; exit 3')
  assert.equal(guardTools(copy.root, loud).unread, 'first words')
  const mute = binaryThat(copy.root, 'exit 4')
  assert.equal(guardTools(copy.root, mute).unread, 'it stopped with status 4')
})

void test('AC-27: printing the live tools says the granted ones through the io', () => {
  const copy = copyOf('cli-shop')
  copies.push(copy.drop)
  const io = keep(copy.root)
  const binary = binaryThat(
    copy.root,
    `echo '{"tools":[{"tool":"shop/read","live":true,"hosts":["a.example"]},{"tool":"pay/x","live":false}]}'`,
  )
  printLiveTools(io, binary, { root: copy.root, granted: ['shop'] })
  assert.deepEqual(io.lines, [
    'Tools, as the guard calls them in a live run:',
    '● live-callable  shop/read (reaches a.example)',
  ])
})
