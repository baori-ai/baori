import assert from 'node:assert/strict'
import { mkdir, symlink, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { test } from 'node:test'

import { currentBranch } from '../src/band/git-branch.js'
import { readBand, renderBand } from '../src/band/band.js'
import { paqadLines } from '../src/band/paqad/estimate-line.js'
import { readPaqadSurface } from '../src/band/paqad/read-surface.js'
import {
  NOW,
  bundlePath,
  paqadProject,
  put,
  sample,
  session,
  stageRow,
} from './__fixtures__/paqad/tree.js'

const read = (root: string, branch: string | null = 'main') => readPaqadSurface(root, branch, NOW)
const hudDir = (root: string): string => join(root, '.paqad/session/hud')

void test('the branch is read from HEAD, from a worktree pointer, and is null when detached or absent', async () => {
  const { root, done } = await paqadProject()
  assert.equal(await currentBranch(root), null)
  await put(root, '.git/HEAD', 'ref: refs/heads/feature/x\n')
  assert.equal(await currentBranch(root), 'feature/x')
  await put(root, '.git/HEAD', '3f1c9a52d4e8b7a6c5d4e3f2a1b0c9d8e7f6a5b4\n')
  assert.equal(await currentBranch(root), null)
  const tree = await paqadProject()
  await put(tree.root, 'real/HEAD', 'ref: refs/heads/wt\n')
  await put(tree.root, 'wt/.git', `gitdir: ${join(tree.root, 'real')}\n`)
  assert.equal(await currentBranch(join(tree.root, 'wt')), 'wt')
  await put(tree.root, 'odd/.git', 'not a pointer\n')
  assert.equal(await currentBranch(join(tree.root, 'odd')), null)
  await tree.done()
  await done()
})

void test('the band finds the branch itself when none is given', async () => {
  const { root, done } = await paqadProject()
  await put(root, '.git/HEAD', 'ref: refs/heads/main\n')
  await session(root, 'ses-sample')
  const view = renderBand(
    await readBand({ root, now: NOW, bootId: 'b', isAlive: () => false, zone: 'UTC' }),
  )
  assert.ok(view.some((line) => line.startsWith('Elapsed') || line.startsWith('Estimate')))
  await done()
})

void test('a heartbeat that is damaged, of another format, without a time or too old does not make a session live', async () => {
  const { root, done } = await paqadProject()
  await session(root, 'ses-sample')
  const live = join(hudDir(root), 'ses-sample.live')
  const beat = await sample('heartbeat.pass.json')
  const fresh = new Date(NOW.getTime() - 5000).toISOString()
  const bad = [
    '{broken',
    JSON.stringify({ ...beat, written_at: fresh, schema: 'paqad.heartbeat/2' }),
    JSON.stringify({ ...beat, written_at: undefined }),
    JSON.stringify({ ...beat, written_at: new Date(NOW.getTime() + 600_000).toISOString() }),
    JSON.stringify({ ...beat, written_at: 'yesterday' }),
  ]
  for (const text of bad) {
    await writeFile(live, text)
    assert.equal((await read(root)).status, 'none', text)
  }
  await writeFile(live, JSON.stringify({ ...beat, written_at: fresh }))
  assert.equal((await read(root)).status, 'ok')
  await done()
})

void test('a hud of the wrong shape reads unknown and a hud with no change reads none', async () => {
  const stop = {
    error: 'rate_limit',
    change: 'c',
    stage: 's',
    stopped_at: 'x',
    resets_at: 'soon',
    auto_resume: true,
  }
  const cases: [Record<string, unknown>, string][] = [
    [{ paused: 'no' }, 'unknown'],
    [{ usage_stop: { ...stop, resets_at: 5 } }, 'unknown'],
    [{ change: [] }, 'unknown'],
    [{ workflow: 'w' }, 'unknown'],
    [{ estimate: 'e' }, 'unknown'],
    [{ generated_at: 'never' }, 'unknown'],
    [{ session_id: 4 }, 'unknown'],
    [{ change: { dir: 4, id: null, branch: 'main' } }, 'unknown'],
    [{ change: { dir: 'a', id: 4, branch: 'main' } }, 'unknown'],
    [{ change: null }, 'none'],
    [{ usage_stop: { ...stop, resets_at: 'soon' } }, 'ok'],
    [{ usage_stop: null, workflow: { started_at: '2026-11-30T08:00:00.000Z' } }, 'ok'],
  ]
  for (const [hud, status] of cases) {
    const { root, done } = await paqadProject()
    await session(root, 's', { hud })
    assert.equal((await read(root)).status, status, JSON.stringify(hud))
    await done()
  }
})

void test('the paused state and the start time come from the hud', async () => {
  const { root, done } = await paqadProject()
  const stop = {
    error: 'rate_limit',
    change: 'c',
    stage: 's',
    stopped_at: 'x',
    resets_at: 'soon',
    auto_resume: true,
  }
  await session(root, 's', {
    hud: { usage_stop: stop, workflow: { started_at: '2026-11-30T08:00:00.000Z' } },
  })
  const live = await read(root)
  assert.equal(
    live.status === 'ok' ? live.value.startedAt?.toISOString() : null,
    '2026-11-30T08:00:00.000Z',
  )
  assert.deepEqual(live.status === 'ok' ? live.value.paused : 'x', { resumesAt: null })
  await done()
})

void test('a hud estimate with no total falls back to the ledger, and a bundle with no ledger gives no stage', async () => {
  const { root, done } = await paqadProject()
  await session(root, 's', { hud: { estimate: { total: 7, basis_line: 'b', lines: [] } } })
  const live = await read(root)
  assert.deepEqual(live.status === 'ok' ? [live.value.estimate, live.value.lastStage] : 'x', [
    null,
    null,
  ])
  await done()
})

void test('a folder in place of a file, or a hud folder that leads outside, reads as nothing safe to use', async () => {
  const { root, done } = await paqadProject()
  await session(root, 's', { hud: { estimate: undefined } })
  await mkdir(join(root, bundlePath('estimate.json')), { recursive: true })
  const folder = await read(root)
  assert.equal(folder.status === 'ok' ? folder.value.estimateUnknown : 'x', true)
  const outside = await paqadProject()
  await session(outside.root, 's')
  const moved = await paqadProject()
  await symlink(hudDir(outside.root), join(moved.root, 'hud-link'))
  await mkdir(join(moved.root, '.paqad/session'), { recursive: true })
  await symlink(hudDir(outside.root), hudDir(moved.root))
  assert.equal((await read(moved.root)).status, 'none')
  await moved.done()
  await outside.done()
  await done()
})

void test('stage rows of another kind, version or document are skipped and an empty ledger gives no stage', async () => {
  const { root, done } = await paqadProject()
  await session(root, 's')
  const row = JSON.parse((await stageRow('review', 'completed')).trim()) as Record<string, unknown>
  const rows = [
    { ...row, kind: 'verify' },
    { ...row, schema_version: 9 },
    { ...row, doc_type: 'paqad.other' },
    { ...row, stage: 7 },
    { ...row, event_status: null },
  ]
  await put(
    root,
    bundlePath('stage-evidence.jsonl'),
    `${rows.map((r) => JSON.stringify(r)).join('\n')}\n`,
  )
  const live = await read(root)
  assert.deepEqual(live.status === 'ok' ? live.value.lastStage : 'x', {
    stage: 'review',
    status: 'unknown',
  })
  await put(root, bundlePath('stage-evidence.jsonl'), `${JSON.stringify(rows[0])}\n`)
  const none = await read(root)
  assert.equal(none.status === 'ok' ? none.value.lastStage : 'x', null)
  await put(root, bundlePath('estimate.json'), '{not json')
  await put(root, bundlePath('stage-evidence.jsonl'), '')
  assert.equal((await read(root)).status, 'ok')
  await done()
})

void test('an estimate whose shape is wrong or that has no change id reads its estimate part unknown', async () => {
  const doc = await sample('estimate.pass.json')
  const wrong = [
    { ...doc, doc_type: 'paqad.cost' },
    { ...doc, change: 7 },
    { ...doc, basis: null },
    { ...doc, currency: 'EUR' },
    { ...doc, stages: [{ stage: 7 }] },
    { ...doc, total: { low: doc.total, high: { wall_ms: 'x' } } },
  ]
  for (const one of wrong) {
    const { root, done } = await paqadProject()
    await session(root, 's', { hud: { estimate: undefined } })
    await put(root, bundlePath('estimate.json'), one)
    const result = await read(root)
    assert.equal(
      result.status === 'ok' ? result.value.estimateUnknown : 'x',
      true,
      JSON.stringify(one).slice(0, 80),
    )
    await done()
  }
})

void test('a damaged ledger estimate or an oversized stage file keeps the hud paused resume time and elapsed line', async () => {
  const { root, done } = await paqadProject()
  const resetsAt = new Date(NOW.getTime() + 3_600_000).toISOString()
  await session(root, 's', {
    hud: {
      estimate: undefined,
      usage_stop: {
        error: 'rate_limit',
        change: 'c',
        stage: 'development',
        stopped_at: NOW.toISOString(),
        resets_at: resetsAt,
        auto_resume: true,
      },
      workflow: { started_at: new Date(NOW.getTime() - 600_000).toISOString() },
    },
  })
  await put(root, bundlePath('estimate.json'), '{not json')
  await put(root, bundlePath('stage-evidence.jsonl'), 'x'.repeat(3 * 1024 * 1024))
  const lines = paqadLines(await read(root), NOW, 'UTC')
  assert.equal(lines.length, 3)
  assert.match(lines[0] ?? '', /^Paused, resumes at \d\d:\d\d$/u)
  assert.deepEqual(lines.slice(1), [
    'Elapsed 10 min, estimate: Paqad status unknown',
    'Paqad status unknown',
  ])
  await done()
})
