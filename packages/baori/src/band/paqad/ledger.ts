import { readPaqadFile } from './files.js'
import { rangeOf } from './hud.js'
import { inert, isNumber, isObject, parseJson } from './text.js'
import { NONE, UNKNOWN, type PaqadLive, type PaqadRange, type PaqadRead } from './types.js'

const LEDGER = ['ledger', 'feature-evidence'] as const
const STATUSES = ['started', 'completed', 'skipped', 'failed', 'redone', 'inferred', 'denied']
const STAGE_KINDS = ['stage_start', 'stage_end']
const ROW_VERSIONS = [1, 2, 3]

const cost = (value: unknown): boolean =>
  isObject(value) && ['wall_ms', 'tokens', 'usd'].every((key) => isNumber(value[key]))

const span = (value: unknown): boolean => isObject(value) && cost(value.low) && cost(value.high)

/** The estimate.json shape of Paqad's schema, for the parts a reader checks: its basis, stages, total and price table. */
function estimateShape(doc: Record<string, unknown>): boolean {
  const basis = doc.basis
  return (
    isObject(basis) &&
    ['history', 'defaults'].includes(basis.kind as string) &&
    ['history', 'no-history', 'too-few', 'too-slow'].includes(basis.reason as string) &&
    isNumber(basis.count) &&
    typeof basis.line === 'string' &&
    Array.isArray(doc.stages) &&
    doc.stages.every((one) => isObject(one) && typeof one.stage === 'string' && span(one)) &&
    span(doc.total) &&
    doc.currency === 'USD' &&
    typeof doc.price_table === 'string'
  )
}

/**
 * The estimate.json of the active bundle. An estimate of another change reads none; an unlisted version, a wrong
 * shape or no total reads unknown (READER-RULES 4 and 7).
 */
export async function readEstimate(
  root: string,
  dir: string,
  changeId: string | null,
): Promise<PaqadRead<PaqadRange>> {
  const file = await readPaqadFile(root, ...LEDGER, dir, 'estimate.json')
  if (file.status !== 'ok') return file
  const doc = parseJson(file.text)
  if (!isObject(doc) || doc.doc_type !== 'paqad.estimate' || doc.schema_version !== 1)
    return UNKNOWN
  const range = rangeOf(doc.total)
  if (typeof doc.change !== 'string' || range === null || !estimateShape(doc)) return UNKNOWN
  return doc.change === changeId ? { status: 'ok', value: range } : NONE
}

/**
 * The newest stage row of the bundle: its stage and status, as inert text. Unparsable lines are skipped, and a last
 * line with no newline yet is still being written, so it is not read (READER-RULES 8).
 */
export async function readLastStage(
  root: string,
  dir: string,
): Promise<PaqadRead<NonNullable<PaqadLive['lastStage']>>> {
  const file = await readPaqadFile(root, ...LEDGER, dir, 'stage-evidence.jsonl')
  if (file.status !== 'ok') return file
  const lines = file.text.split('\n').slice(0, -1)
  for (const line of lines.reverse()) {
    const row = parseJson(line)
    if (
      !isObject(row) ||
      row.doc_type !== 'paqad.stage-evidence' ||
      !ROW_VERSIONS.includes(row.schema_version as number) ||
      !STAGE_KINDS.includes(row.kind as string) ||
      typeof row.stage !== 'string'
    )
      continue
    const status = STATUSES.includes(row.event_status as string)
      ? String(row.event_status)
      : 'unknown'
    return { status: 'ok', value: { stage: inert(row.stage), status } }
  }
  return NONE
}
