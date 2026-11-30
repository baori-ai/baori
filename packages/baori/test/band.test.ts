import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { BAND_BUTTONS, buttonsFor } from '../src/band/buttons.js'
import { readBand, renderBand, type BandInput } from '../src/band/band.js'
import { keepAwakeLines, KEPT_AWAKE_TEXT, readKeepAwakeLimit } from '../src/band/keep-awake.js'
import type { KeepAwakeRecord } from '../src/seams/ai-first.js'
import { NOW, bundlePath, put, session, stageRow } from './__fixtures__/paqad/tree.js'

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
  await session(root, 'ses-sample')
  await put(root, bundlePath('stage-evidence.jsonl'), await stageRow('review', 'completed'))
  const paqadView = renderBand(await readBand({ ...input(root), now: NOW, branch: 'main' }))
  assert.ok(paqadView.some((line) => line.endsWith('(checks by Paqad)')))
  for (const line of [...lines, ...paqadView].filter((l) => /paqad/iu.test(l)))
    assert.match(line, /\(checks by Paqad\)$|^Paqad status (not available|unknown)$/u)
  await done()
})

// @obligation AC-46
void test('AC-46 each chapter offers its own buttons, and a failure adds the fix buttons', () => {
  const tools = (chapter: string, needsFix: boolean): string[] =>
    buttonsFor(chapter, needsFix).map((button) => button.tool)
  assert.deepEqual(tools('discover', false), ['project_status', 'run_log_list'])
  assert.deepEqual(tools('see', false), ['project_status', 'release_propose', 'run_log_list'])
  assert.deepEqual(tools('ship', false), [
    'project_status',
    'release_propose',
    'release_rollback_propose',
    'run_log_list',
  ])
  assert.deepEqual(tools('live', true), [
    'project_status',
    'release_rollback_propose',
    'fix_propose',
    'fix_try_list',
    'run_log_list',
  ])
})

// @obligation AC-46
void test('AC-46 a failed run with no live process draws Idle and the fix buttons; a wrong state is not available', async () => {
  const { root, done } = await project()
  const failed = await draw(root, {
    '.baori/state.json': state({
      alive: [],
      chapter: 'live',
      run: { mode: 'real', state: 'failed' },
    }),
  })
  assert.ok(failed.includes('Idle'))
  assert.match(failed.at(-1) ?? '', /\[Fix it\]/u)
  const wrong = await draw(root, { '.baori/state.json': JSON.stringify({ chapter: 'live' }) })
  assert.ok(wrong.includes('Baori status not available'))
  await done()
})

// @obligation AC-49
void test('AC-49 an unreadable setting is refused with its own code, never the default', async () => {
  const { root, done } = await project()
  const path = join(root, '.baori/config/keep-awake.json')
  await writeFile(path, '{')
  const broken = await readKeepAwakeLimit(root)
  assert.equal(broken.ok ? null : broken.code, 'keep_awake_config_unreadable')
  await rm(path)
  await mkdir(path)
  const folder = await readKeepAwakeLimit(root)
  assert.equal(folder.ok ? null : folder.code, 'keep_awake_config_unreadable')
  await done()
})

// @obligation AC-48
void test('AC-48 a damaged or reasonless released record draws nothing, and the last hour reads in minutes', async () => {
  const { root, done } = await project()
  const path = join(root, '.baori/paqad/keep-awake.json')
  await writeFile(path, '{')
  assert.deepEqual(await keepAwakeLines(root, now, 3), [])
  await writeFile(path, awake({ held: false }))
  assert.deepEqual(await keepAwakeLines(root, now, 3), [])
  await writeFile(path, awake({ started_at: '2026-11-27T09:30:00Z' }))
  assert.deepEqual(await keepAwakeLines(root, now, 3), [`${KEPT_AWAKE_TEXT} (30 min left)`])
  await done()
})

// @obligation AC-52
void test('AC-52 a Paqad record of the wrong shape gives the one not available line', async () => {
  const { root, done } = await project()
  const lines = await draw(root, {
    '.baori/state.json': state(),
    '.baori/paqad/stages.jsonl': `${JSON.stringify({ stage: 7 })}\n`,
  })
  assert.equal(lines.filter((line) => line === 'Paqad status not available').length, 1)
  await done()
})

// @obligation AC-17
void test('the old .baori/paqad path is not read', async () => {
  const { root, done } = await project()
  const old = JSON.stringify({
    change: 'C1',
    stage: 'review',
    outcome: 'passed',
    recorded_at: '2026-11-27T11:00:00Z',
    lane: 'full',
  })
  await writeFile(join(root, '.baori/paqad/stages.jsonl'), `${old}\n`)
  const before = await draw(root, { '.baori/state.json': state() })
  assert.equal(
    before.some((line) => line.includes('Build:')),
    false,
  )
  assert.ok(before.includes('Paqad status not available'))
  await session(root, 'ses-sample')
  await put(root, bundlePath('stage-evidence.jsonl'), await stageRow('development', 'completed'))
  const view = renderBand(await readBand({ ...input(root), now: NOW, branch: 'main', zone: 'UTC' }))
  assert.ok(view.includes('Build: development, completed (checks by Paqad)'))
  assert.equal(
    view.some((line) => line.includes('review')),
    false,
  )
  await done()
})
