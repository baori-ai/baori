import assert from 'node:assert/strict'
import { rename, rm, symlink, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { test } from 'node:test'

import { type BandInput, readBand, renderBand } from '../src/band/band.js'
import { paqadLines } from '../src/band/paqad/estimate-line.js'
import { type PaqadLive, type PaqadRead, readPaqadSurface } from '../src/band/paqad/read-surface.js'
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
const band = (root: string): BandInput => ({
  root,
  now: NOW,
  bootId: 'b',
  isAlive: () => false,
  branch: 'main',
  zone: 'UTC',
})
const noEstimate = { estimate: undefined, usage_stop: undefined }
const estimateUnknown = (result: PaqadRead<PaqadLive>): boolean =>
  result.status === 'ok' && result.value.estimateUnknown === true

// @obligation AC-5
void test('pass samples read ok with the extra field ignored', async () => {
  const { root, done } = await paqadProject()
  await session(root, 'ses-sample')
  const hud = await read(root)
  assert.deepEqual(hud.status === 'ok' ? hud.value.estimate : null, {
    lowMs: 4_200_000,
    highMs: 14_700_000,
  })
  await session(root, 'ses-two', { hud: noEstimate })
  await put(root, bundlePath('estimate.json'), await sample('estimate.pass.json'))
  await rm(join(root, '.paqad/session/hud/ses-sample.live'))
  const ledger = await read(root)
  assert.deepEqual(ledger.status === 'ok' ? ledger.value.estimate : 'not ok', {
    lowMs: 4_200_000,
    highMs: 14_700_000,
  })
  await done()
})

// @obligation AC-6
void test('unknown major and unparsable files read as status unknown', async () => {
  const cases: Record<string, (root: string) => Promise<void>> = {
    'hud fail sample': (root) => session(root, 's', { hud: { active: 'yes' } }),
    'hud major 4': (root) => session(root, 's', { hud: { schema: 'paqad.hud/4' } }),
    'hud that does not parse': async (root) => {
      await session(root, 's')
      await writeFile(join(root, '.paqad/session/hud/s.json'), '{not json')
    },
    'estimate fail sample': async (root) => {
      await session(root, 's', { hud: noEstimate })
      await put(root, bundlePath('estimate.json'), await sample('estimate.fail.json'))
    },
    'estimate with an unlisted schema_version': async (root) => {
      await session(root, 's', { hud: noEstimate })
      const doc = { ...(await sample('estimate.pass.json')), schema_version: 9 }
      await put(root, bundlePath('estimate.json'), doc)
    },
  }
  for (const [name, arrange] of Object.entries(cases)) {
    const { root, done } = await paqadProject()
    await arrange(root)
    const result = await read(root)
    const ofHud = name.startsWith('hud')
    assert.ok(ofHud ? result.status === 'unknown' : estimateUnknown(result), name)
    const lines = paqadLines(result, NOW, 'UTC')
    if (ofHud) assert.deepEqual(lines, ['Paqad status unknown'])
    else assert.deepEqual(lines, ['Paqad status unknown', 'Paqad status not available'])
    const shown = renderBand(await readBand(band(root)))
    assert.ok(
      shown.some((line) => line.includes('Paqad status unknown')),
      name,
    )
    await done()
  }
})

// @obligation AC-7
void test('a missing file is no data', async () => {
  const { root, done } = await paqadProject()
  assert.equal((await read(root)).status, 'none')
  await session(root, 'ses-sample', { hud: noEstimate })
  const lines = renderBand(await readBand(band(root)))
  assert.equal(
    lines.some((line) => line.startsWith('Elapsed') || line.startsWith('Estimate')),
    false,
  )
  assert.ok(lines.includes('Paqad status not available'))
  await done()
})

// @obligation AC-8
void test('a name holding .tmp is never read', async () => {
  const { root, done } = await paqadProject()
  await session(root, 'ses-sample')
  const hud = join(root, '.paqad/session/hud')
  await rename(join(hud, 'ses-sample.json'), join(hud, 'ses-sample.json.tmp'))
  assert.equal((await read(root)).status, 'none')
  await rename(join(hud, 'ses-sample.live'), join(hud, 'ses-sample.live.tmp'))
  assert.equal((await read(root)).status, 'none')
  await done()
})

// eslint-disable-next-line no-control-regex -- the test looks for control characters
const CONTROL = /[\u0000-\u0009\u000b-\u001f\u007f-\u009f]/u
const FORMAT = /[\u200b-\u200f\u202a-\u202e\u2060\u2066-\u2069\ufeff]/u

// @obligation AC-9
void test('the reader stays inside .paqad and prints inert text', async () => {
  const { root, done } = await paqadProject()
  const outside = await paqadProject()
  await session(root, 'ses-sample')
  await put(outside.root, 'hud.json', await sample('hud-snapshot.pass.json'))
  const hud = join(root, '.paqad/session/hud')
  await rm(join(hud, 'ses-sample.json'))
  await symlink(join(outside.root, 'hud.json'), join(hud, 'ses-sample.json'))
  assert.equal((await read(root)).status, 'unknown')
  await rm(join(hud, 'ses-sample.json'))
  await writeFile(join(hud, 'ses-sample.json'), 'x'.repeat(3 * 1024 * 1024))
  assert.equal((await read(root)).status, 'unknown')
  await session(root, 'ses-sample', {
    hud: { estimate: { basis_line: '\u001b[31m\u202ered\u2069', total: null } },
  })
  await put(
    root,
    bundlePath('stage-evidence.jsonl'),
    await stageRow(
      'dev\u001b]8;;x\u0007el\u202a\u202d\u2066\u200e\u200f\u200b\u200c\u200d\u2060\ufeffop',
      'completed',
    ),
  )
  const shown = paqadLines(await read(root), NOW, 'UTC').join('\n')
  assert.ok(shown.includes('Build: dev ]8;;x elop, completed'))
  assert.equal(CONTROL.test(shown), false)
  assert.equal(FORMAT.test(shown), false)
  await outside.done()
  await done()
})

// @obligation AC-9
void test('a folder of .paqad that leads outside the project and a missing .paqad both read none', async () => {
  const { root, done } = await paqadProject()
  const outside = await paqadProject()
  assert.equal((await read(root)).status, 'none')
  await session(outside.root, 'ses-sample')
  await symlink(join(outside.root, '.paqad'), join(root, '.paqad'))
  assert.equal((await read(root)).status, 'none')
  await outside.done()
  await done()
})

// @obligation AC-10
void test('the live session of the current branch is shown', async () => {
  const { root, done } = await paqadProject()
  await session(root, 'stale', { beatAgeMs: 300_000 })
  assert.equal((await read(root)).status, 'none')
  await session(root, 'other', { change: { branch: 'feature/other' } })
  assert.equal((await read(root)).status, 'none')
  await session(root, 'live', { hud: { generated_at: '2026-11-30T09:00:10.000Z' } })
  const shown = await read(root)
  assert.deepEqual(shown.status === 'ok' ? shown.value.estimate?.highMs : null, 14_700_000)
  assert.equal((await read(root, null)).status, 'none')
  await done()
})

// @obligation AC-11
void test('the ledger estimate is the fallback for the active change only', async () => {
  const { root, done } = await paqadProject()
  await session(root, 'ses-sample', { hud: noEstimate })
  assert.equal((await read(root)).status, 'ok')
  await put(root, bundlePath('estimate.json'), await sample('estimate.pass.json'))
  const found = await read(root)
  assert.equal(found.status === 'ok' ? found.value.estimate?.lowMs : null, 4_200_000)
  const other = { ...(await sample('estimate.pass.json')), change: '01M8NP158A78MTTWFG2TAD45CX' }
  await put(root, bundlePath('estimate.json'), other)
  const elsewhere = await read(root)
  assert.equal(elsewhere.status === 'ok' ? elsewhere.value.estimate : 'x', null)
  const noTotal = { ...(await sample('estimate.pass.json')), total: undefined }
  await put(root, bundlePath('estimate.json'), noTotal)
  assert.ok(estimateUnknown(await read(root)))
  await done()
})

void test('the Build line reads the newest complete stage row of the bundle and skips damaged ones', async () => {
  const { root, done } = await paqadProject()
  await session(root, 'ses-sample', { hud: { workflow: null } })
  const rows =
    (await stageRow('planning', 'completed')) +
    (await stageRow('development', 'failed')) +
    '{broken\n'
  await put(
    root,
    bundlePath('stage-evidence.jsonl'),
    `${rows}${(await stageRow('review', 'started')).trim()}`,
  )
  const live = await read(root)
  assert.deepEqual(live.status === 'ok' ? live.value.lastStage : null, {
    stage: 'development',
    status: 'failed',
  })
  const view = renderBand(await readBand(band(root)))
  assert.ok(view.includes('Build: development, failed (checks by Paqad)'))
  assert.match(view.at(-1) ?? '', /\[Fix it\]/u)
  await put(root, bundlePath('stage-evidence.jsonl'), await stageRow('review', 'brand-new'))
  const odd = await read(root)
  assert.equal(odd.status === 'ok' ? odd.value.lastStage?.status : null, 'unknown')
  await done()
})

void test('a hud with no change, or a bundle name that is a path, gives no ledger read', async () => {
  const { root, done } = await paqadProject()
  await session(root, 'a', { hud: { change: null } })
  assert.equal((await read(root)).status, 'none')
  await session(root, 'a', { change: { dir: '../../etc' }, hud: noEstimate })
  const live = await read(root)
  assert.equal(live.status === 'ok' ? live.value.estimate : 'x', null)
  await done()
})
