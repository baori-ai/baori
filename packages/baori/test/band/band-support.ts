/** A scratch project of the band tests, its state file and its keep-awake record. */
import { mkdir, mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import type { BandInput } from '../../src/band/band.js'
import type { KeepAwakeRecord } from '../../src/seams/ai-first.js'

export const now = new Date('2026-11-27T12:00:00Z')
export const hour = 3_600_000

export async function project(): Promise<{ root: string; done: () => Promise<void> }> {
  const root = await mkdtemp(join(tmpdir(), 'baori-band-'))
  await mkdir(join(root, '.baori', 'paqad'), { recursive: true })
  await mkdir(join(root, '.baori', 'config'), { recursive: true })
  return { root, done: () => rm(root, { recursive: true, force: true }) }
}

export const input = (root: string, isAlive = (): boolean => true): BandInput => ({
  root,
  now,
  bootId: 'boot-1',
  isAlive,
})

export const state = (extra: Record<string, unknown> = {}): string =>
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

export const awake = (over: Partial<KeepAwakeRecord>): string =>
  JSON.stringify({
    schema_version: 1,
    held: true,
    started_at: '2026-11-27T11:00:00Z',
    limit_ms: 3 * hour,
    ...over,
  })
