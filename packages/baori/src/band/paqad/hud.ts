import { readPaqadFile } from './files.js'
import { isNumber, isObject, parseJson, toDate } from './text.js'
import { NONE, UNKNOWN, type PaqadRange, type PaqadRead } from './types.js'

export interface Hud {
  readonly branch: string | null
  readonly changeId: string | null
  /** The active change's bundle folder under .paqad/ledger/feature-evidence/. */
  readonly changeDir: string | null
  readonly generatedAt: number
  readonly startedAt: Date | null
  readonly estimate: PaqadRange | null
  readonly paused: { readonly resumesAt: Date | null } | null
}

const nullableString = (value: unknown): value is string | null =>
  value === null || typeof value === 'string'

/** A bundle folder name is one plain name: never a path. */
const BUNDLE = /^[A-Za-z0-9][A-Za-z0-9._-]*$/u

export function rangeOf(total: unknown): PaqadRange | null {
  if (!isObject(total) || !isObject(total.low) || !isObject(total.high)) return null
  const { wall_ms: low } = total.low
  const { wall_ms: high } = total.high
  return isNumber(low) && isNumber(high) ? { lowMs: low, highMs: high } : null
}

function pausedOf(hud: Record<string, unknown>): Hud['paused'] | undefined {
  const { paused, usage_stop: stop } = hud
  if (!Array.isArray(paused) || !(stop === undefined || stop === null || isObject(stop)))
    return undefined
  if (isObject(stop) && !nullableString(stop.resets_at)) return undefined
  if (paused.length === 0 && !isObject(stop)) return null
  const resumes = isObject(stop) ? toDate(stop.resets_at) : null
  return { resumesAt: resumes }
}

const objectOrNull = (value: unknown): value is Record<string, unknown> | null =>
  value === null || isObject(value)

/** The top-level fields the band relies on, checked against Paqad's schema. */
const shapeOk = (hud: Record<string, unknown>): boolean =>
  hud.schema === 'paqad.hud/3' &&
  typeof hud.session_id === 'string' &&
  typeof hud.active === 'boolean' &&
  toDate(hud.generated_at) !== null &&
  objectOrNull(hud.change) &&
  objectOrNull(hud.workflow) &&
  (hud.estimate === undefined || objectOrNull(hud.estimate))

function changeOf(
  change: Record<string, unknown>,
): Pick<Hud, 'branch' | 'changeId' | 'changeDir'> | undefined {
  const { dir, id, branch } = change
  if (typeof dir !== 'string' || !nullableString(id) || !nullableString(branch)) return undefined
  return { branch, changeId: id, changeDir: BUNDLE.test(dir) ? dir : null }
}

/** What the band takes from a checked snapshot. */
function valueOf(hud: Record<string, unknown>, change: Record<string, unknown>): Hud | undefined {
  const found = changeOf(change)
  const paused = pausedOf(hud)
  if (found === undefined || paused === undefined) return undefined
  const workflow = hud.workflow as Record<string, unknown> | null
  const estimate = hud.estimate as Record<string, unknown> | null | undefined
  return {
    ...found,
    generatedAt: toDate(hud.generated_at)?.getTime() ?? 0,
    startedAt: toDate(workflow?.started_at),
    estimate: rangeOf(estimate?.total),
    paused,
  }
}

/** One hud snapshot, validated for what the band reads. An unlisted major or a wrong shape is unknown. */
export async function readHud(root: string, session: string): Promise<PaqadRead<Hud>> {
  const file = await readPaqadFile(root, 'session', 'hud', `${session}.json`)
  if (file.status !== 'ok') return file
  const hud = parseJson(file.text)
  if (!isObject(hud) || !shapeOk(hud)) return UNKNOWN
  if (hud.change === null) return NONE
  const value = valueOf(hud, hud.change as Record<string, unknown>)
  return value === undefined ? UNKNOWN : { status: 'ok', value }
}
