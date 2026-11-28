import { readFile } from 'node:fs/promises'
import { join } from 'node:path'

import type { KeepAwakeRecord, SeamError } from '../seams/ai-first.js'

/** The words the band shows while Paqad's lane holds keep-awake (AF-D168). */
export const KEPT_AWAKE_TEXT = 'Computer kept awake, screen can still lock'

const DEFAULT_LIMIT_HOURS = 3
const MAX_LIMIT_HOURS = 12

const hourMs = 3_600_000
const reasons = ['finished', 'failed', 'crashed', 'time_limit'] as const
const letGo: Record<(typeof reasons)[number], string> = {
  finished: 'the build finished',
  failed: 'the build failed',
  crashed: 'the build crashed',
  time_limit: 'the time limit ran out',
}

/** Where Paqad writes its keep-awake record (a builder choice, recorded in the decisions file). */
const keepAwakeRecordPath = (root: string): string =>
  join(root, '.baori', 'paqad', 'keep-awake.json')

/** Where the hard time limit is configured (AF-D168). */
const keepAwakeConfigPath = (root: string): string =>
  join(root, '.baori', 'config', 'keep-awake.json')

const isMissing = (error: unknown): boolean =>
  typeof error === 'object' && error !== null && (error as { code?: unknown }).code === 'ENOENT'

async function readJson(path: string): Promise<{ found: false } | { found: true; value: unknown }> {
  let text: string
  try {
    text = await readFile(path, 'utf8')
  } catch (error) {
    if (isMissing(error)) return { found: false }
    throw error
  }
  return { found: true, value: JSON.parse(text) as unknown }
}

const refusal = (code: string, next_step: string): { ok: false } & SeamError => ({
  ok: false,
  code,
  next_step,
})

/** The limit in hours: the default 3 when there is no file, a refusal for anything outside 1 to 12. */
export async function readKeepAwakeLimit(
  root: string,
): Promise<{ ok: true; limitHours: number } | ({ ok: false } & SeamError)> {
  const fix = `Edit ${keepAwakeConfigPath(root)} so limit_hours is a number above 0 and at most ${String(MAX_LIMIT_HOURS)}, then run baori band again.`
  let file: Awaited<ReturnType<typeof readJson>>
  try {
    file = await readJson(keepAwakeConfigPath(root))
  } catch {
    return refusal('keep_awake_config_unreadable', fix)
  }
  if (!file.found) return { ok: true, limitHours: DEFAULT_LIMIT_HOURS }
  const hours = (file.value as { limit_hours?: unknown } | null)?.limit_hours
  if (typeof hours !== 'number' || !(hours > 0) || hours > MAX_LIMIT_HOURS)
    return refusal('keep_awake_limit_invalid', fix)
  return { ok: true, limitHours: hours }
}

const isRecord = (value: unknown): value is KeepAwakeRecord => {
  const v = value as Partial<KeepAwakeRecord> | null
  return (
    typeof v === 'object' &&
    v !== null &&
    v.schema_version === 1 &&
    typeof v.held === 'boolean' &&
    typeof v.started_at === 'string' &&
    !Number.isNaN(Date.parse(v.started_at)) &&
    typeof v.limit_ms === 'number' &&
    (v.released_reason === undefined || reasons.includes(v.released_reason))
  )
}

/** The time left, in words: "2 h 5 min left". */
function timeLeftText(ms: number): string {
  const minutes = Math.max(1, Math.ceil(ms / 60_000))
  const hours = Math.floor(minutes / 60)
  return hours === 0
    ? `${String(minutes)} min left`
    : `${String(hours)} h ${String(minutes % 60)} min left`
}

/**
 * The keep-awake lines of the band. The awake line shows only for a record that is held, whose time is not up
 * under the shorter of Paqad's limit and the configured one. A released, damaged or missing record never draws it.
 */
export async function keepAwakeLines(
  root: string,
  now: Date,
  limitHours: number,
): Promise<readonly string[]> {
  let file: Awaited<ReturnType<typeof readJson>>
  try {
    file = await readJson(keepAwakeRecordPath(root))
  } catch {
    return []
  }
  if (!file.found || !isRecord(file.value)) return []
  const record = file.value
  if (!record.held)
    return record.released_reason === undefined
      ? []
      : [`Keep-awake let go: ${letGo[record.released_reason]}.`]
  const limit = Math.min(record.limit_ms, limitHours * hourMs)
  const left = Date.parse(record.started_at) + limit - now.getTime()
  return left > 0 ? [`${KEPT_AWAKE_TEXT} (${timeLeftText(left)})`] : []
}
