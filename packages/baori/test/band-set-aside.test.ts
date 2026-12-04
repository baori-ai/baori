import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { readBand, renderBand, type BandInput } from '../src/band/band.js'

const now = new Date('2026-11-27T12:00:00Z')

const input = (root: string): BandInput => ({ root, now, bootId: 'boot-1', isAlive: () => true })

async function project(): Promise<{ root: string; done: () => Promise<void> }> {
  const root = await mkdtemp(join(tmpdir(), 'baori-band-aside-'))
  await mkdir(join(root, '.baori', 'paqad'), { recursive: true })
  return { root, done: () => rm(root, { recursive: true, force: true }) }
}

const state = (): string =>
  JSON.stringify({
    schema_version: '1.0.0',
    doc_type: 'baori.state',
    source: 'baori',
    as_of: '2026-11-27T11:59:00Z',
    project: { name: 'shop' },
    alive: [],
    chapter: 'build',
    waiting: [],
  })

// @obligation AC-1605
void test('AC-1605 with Baori set aside the band draws Paqad-only lines with no Baori status or buttons, and the scrub hook stays', async () => {
  const { root, done } = await project()
  try {
    await writeFile(join(root, '.baori/state.json'), state())
    const open = renderBand(await readBand(input(root))).join('\n')
    assert.match(open, /shop: /u)
    assert.match(open, /Buttons:/u)
    const aside = await readBand({ ...input(root), isSetAside: () => Promise.resolve(true) })
    const text = renderBand(aside).join('\n')
    assert.deepEqual(aside.buttons, [])
    assert.doesNotMatch(text, /shop|Idle|Working|Buttons:|Keep-awake|Baori status/u)
    assert.match(text, /^Paqad/u)
    const plugin = readFileSync(
      new globalThis.URL('../../../plugins/baori/plugin.json', import.meta.url),
      'utf8',
    )
    assert.match(plugin, /hook:scrub/u)
  } finally {
    await done()
  }
})
