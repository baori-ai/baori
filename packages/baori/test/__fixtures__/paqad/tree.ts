import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'

/** One second after Paqad's sample snapshot was generated. */
export const NOW = new Date('2026-11-30T09:00:30.000Z')
export const BUNDLE = 'ORD-7-add-csv-export-01M8NP158A78MTTWFG2TAD45CW'
export const CHANGE = '01M8NP158A78MTTWFG2TAD45CW'

type Json = Record<string, unknown>

export const sample = async (name: string): Promise<Json> =>
  JSON.parse(await readFile(join(import.meta.dirname, name), 'utf8')) as Json

export interface Tree {
  readonly root: string
  readonly done: () => Promise<void>
}

export async function paqadProject(): Promise<Tree> {
  const root = await mkdtemp(join(tmpdir(), 'baori-paqad-'))
  return { root, done: () => rm(root, { recursive: true, force: true }) }
}

/** Writes a file under the project root, making its folders. */
export async function put(root: string, path: string, content: string | Json): Promise<void> {
  const file = join(root, path)
  await mkdir(dirname(file), { recursive: true })
  await writeFile(file, typeof content === 'string' ? content : JSON.stringify(content))
}

export interface SessionOptions {
  /** How old the heartbeat is, in milliseconds. 10 s when not given. */
  readonly beatAgeMs?: number
  /** Replaces or adds top-level hud fields; undefined removes one. */
  readonly hud?: Json
  readonly change?: Json
}

/** A live (or stale) session: the sample hud with changes, and its heartbeat. */
export async function session(
  root: string,
  id: string,
  options: SessionOptions = {},
): Promise<void> {
  const hud: Json = { ...(await sample('hud-snapshot.pass.json')), session_id: id, ...options.hud }
  if (options.change !== undefined) hud.change = { ...(hud.change as Json), ...options.change }
  const kept = Object.entries(hud).filter(([, value]) => value !== undefined)
  const clean = Object.fromEntries(kept)
  const beat = {
    ...(await sample('heartbeat.pass.json')),
    session_id: id,
    written_at: new Date(NOW.getTime() - (options.beatAgeMs ?? 10_000)).toISOString(),
  }
  await put(root, `.paqad/session/hud/${id}.json`, clean)
  await put(root, `.paqad/session/hud/${id}.live`, beat)
}

export const bundlePath = (file: string, bundle = BUNDLE): string =>
  `.paqad/ledger/feature-evidence/${bundle}/${file}`

/** One stage row, in the shape of Paqad's stage-evidence sample. */
export async function stageRow(stage: string, status: string, kind = 'stage_end'): Promise<string> {
  const row = { ...(await sample('stage-evidence.pass.json')), stage, event_status: status, kind }
  return `${JSON.stringify(row)}\n`
}
