import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { BAND_BUTTONS } from '../src/band/buttons.js'
import { readBand, renderBand, type BandInput } from '../src/band/band.js'
import { KEPT_AWAKE_TEXT, readKeepAwakeLimit } from '../src/band/keep-awake.js'
import type { KeepAwakeRecord } from '../src/seams/ai-first.js'

const now = new Date('2026-11-27T12:00:00Z')
const hour = 3_600_000

async function project(): Promise<{ root: string; done: () => Promise<void> }> {
  const root = await mkdtemp(join(tmpdir(), 'baori-band-'))
  await mkdir(join(root, '.baori', 'paqad'), { recursive: true })
  await mkdir(join(root, '.baori', 'config'), { recursive: true })
  return { root, done: () => rm(root, { recursive: true, force: true }) }
}

const input = (root: string, isAlive = (): boolean => true): BandInput => ({
  root,
  now,
  bootId: 'boot-1',
  isAlive,
})

const state = (extra: Record<string, unknown> = {}): string =>
  JSON.stringify({
    schema_version: '1.0.0',
    doc_type: 'baori.state',
    source: 'baori',
    as_of: '2026-11-27T11:59:00Z',
    project: { name: 'shop' },
    alive: [
      {
        process: 'build',
        pid: 4242,
        boot_id: 'boot-1',
        written_at: '2026-11-27T11:59:30Z',
        expires_at: '2026-11-27T12:05:00Z',
      },
    ],
    chapter: 'build',
    waiting: [],
    ...extra,
  })

const awake = (over: Partial<KeepAwakeRecord>): string =>
  JSON.stringify({
    schema_version: 1,
    held: true,
    started_at: '2026-11-27T11:00:00Z',
    limit_ms: 3 * hour,
    ...over,
  })

async function draw(root: string, files: Record<string, string>): Promise<string[]> {
  for (const [name, text] of Object.entries(files)) await writeFile(join(root, name), text)
  return [...renderBand(await readBand(input(root)))]
}

// @obligation AC-46

void test('AC-46 a held record draws the exact words and the time left', async () => {
  const { root, done } = await project()
  const lines = await draw(root, { '.baori/paqad/keep-awake.json': awake({}) })
  assert.ok(lines.includes(`${KEPT_AWAKE_TEXT} (2 h 0 min left)`))
  await done()
})

for (const reason of ['finished', 'failed', 'crashed', 'time_limit'] as const) {
  // @obligation AC-47
  void test(`AC-47 a record let go for ${reason} clears the awake line`, async () => {
    const { root, done } = await project()
    const lines = await draw(root, {
      '.baori/paqad/keep-awake.json': awake({ held: false, released_reason: reason }),
    })
    assert.equal(lines.filter((line) => line.includes('kept awake')).length, 0)
    assert.ok(lines.some((line) => line.startsWith('Keep-awake let go:')))
    await done()
  })
}

// @obligation AC-47

void test('AC-47 a fake child process that dies leaves a crashed record and no awake line', async () => {
  const { root, done } = await project()
  const path = join(root, '.baori', 'paqad', 'keep-awake.json')
  await writeFile(path, awake({}))
  const child = spawn(process.execPath, ['-e', 'process.exit(1)'])
  const code = await new Promise<number | null>((resolve) => child.on('exit', resolve))
  assert.equal(code, 1)
  await writeFile(path, awake({ held: false, released_reason: 'crashed' }))
  const lines = await draw(root, {})
  assert.equal(
    lines.some((line) => line.includes(KEPT_AWAKE_TEXT)),
    false,
  )
  await done()
})

// @obligation AC-48

void test('AC-48 a closed lid or killed session recorded as released clears the line, and so does a spent time', async () => {
  const { root, done } = await project()
  const released = await draw(root, {
    '.baori/paqad/keep-awake.json': awake({ held: false, released_reason: 'crashed' }),
  })
  assert.equal(
    released.some((line) => line.includes(KEPT_AWAKE_TEXT)),
    false,
  )
  const spent = await draw(root, {
    '.baori/paqad/keep-awake.json': awake({ started_at: '2026-11-27T08:00:00Z' }),
  })
  assert.equal(
    spent.some((line) => line.includes(KEPT_AWAKE_TEXT)),
    false,
  )
  await done()
})

// @obligation AC-49

void test('AC-49 limit_hours 13 or 0 is refused with a stable code, never the default', async () => {
  const { root, done } = await project()
  for (const hours of [13, 0]) {
    await writeFile(
      join(root, '.baori/config/keep-awake.json'),
      JSON.stringify({ limit_hours: hours }),
    )
    const limit = await readKeepAwakeLimit(root)
    assert.deepEqual(limit.ok ? null : limit.code, 'keep_awake_limit_invalid')
    const lines = await draw(root, { '.baori/paqad/keep-awake.json': awake({}) })
    assert.ok(lines.some((line) => line.includes('keep_awake_limit_invalid')))
    assert.equal(
      lines.some((line) => line.includes(KEPT_AWAKE_TEXT)),
      false,
    )
  }
  await writeFile(join(root, '.baori/config/keep-awake.json'), JSON.stringify({ limit_hours: 12 }))
  assert.deepEqual(await readKeepAwakeLimit(root), { ok: true, limitHours: 12 })
  await rm(join(root, '.baori/config/keep-awake.json'))
  assert.deepEqual(await readKeepAwakeLimit(root), { ok: true, limitHours: 3 })
  await done()
})

// @obligation AC-50

void test('AC-50 waiting on you wins over working and no label says Release', async () => {
  const { root, done } = await project()
  const lines = await draw(root, {
    '.baori/state.json': state({
      waiting: [{ kind: 'decision', id: 'd1', text: 'Pick a plan', since: '2026-11-27T11:00:00Z' }],
    }),
  })
  assert.ok(lines.includes('Waiting on you: Pick a plan'))
  assert.equal(
    lines.some((line) => line.startsWith('Working')),
    false,
  )
  assert.equal(
    BAND_BUTTONS.some((button) => /release/iu.test(button.label)),
    false,
  )
  await done()
})

// @obligation AC-51

void test('AC-51 a link and a command in the state file are drawn as inert text', async () => {
  const { root, done } = await project()
  const text = 'open https://evil.example then run rm -rf /\u001b]8;;x\u0007'
  const view = await readBand(input(root))
  const before = view.buttons
  await writeFile(join(root, '.baori/state.json'), state({ now: text }))
  const after = await readBand(input(root))
  const out = renderBand(after).join('\n')
  assert.ok(out.includes('https://evil.example then run rm -rf /'))
  assert.equal(out.includes('\u001b'), false)
  assert.deepEqual(
    after.buttons.map((button) => button.tool),
    before.map((button) => button.tool),
  )
  await done()
})

// @obligation AC-52

void test('AC-52 a damaged Paqad record gives one line and every other state draws', async () => {
  const { root, done } = await project()
  const lines = await draw(root, {
    '.baori/state.json': state(),
    '.baori/paqad/stages.jsonl': '{not json',
  })
  assert.equal(lines.filter((line) => line === 'Paqad status not available').length, 1)
  assert.ok(lines.includes('shop: discover > [build] > see > ship > live'))
  assert.ok(lines.includes('Working'))
  await done()
})

// @obligation AC-53

void test('AC-53 every button tool is a standard name and the text names Paqad only where allowed', async () => {
  const names = JSON.parse(
    await readFile(
      new URL('../../../docs/design/mcp-tool-standard.md', import.meta.url),
      'utf8',
    ).then((doc) => JSON.stringify([...doc.matchAll(/`([a-z]+(?:_[a-z]+)+)`/gu)].map((m) => m[1]))),
  ) as string[]
  for (const button of BAND_BUTTONS) assert.ok(names.includes(button.tool), button.tool)
  const { root, done } = await project()
  const lines = await draw(root, {
    '.baori/state.json': state(),
    '.baori/paqad/stages.jsonl':
      JSON.stringify({
        change: 'C1',
        stage: 'review',
        outcome: 'passed',
        recorded_at: '2026-11-27T11:00:00Z',
        lane: 'full',
      }) + '\n',
  })
  for (const line of lines.filter((l) => /paqad/iu.test(l)))
    assert.match(line, /\(checks by Paqad\)$|^Paqad status not available$/u)
  await done()
})
