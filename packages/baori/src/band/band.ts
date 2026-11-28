import { readFile } from 'node:fs/promises'
import { join } from 'node:path'

import { readBaoriState, type BaoriState } from '@baori/contract'

import type { PaqadStageRecord, SeamError } from '../seams/ai-first.js'
import { buttonsFor, type BandButton } from './buttons.js'
import { keepAwakeLines, readKeepAwakeLimit } from './keep-awake.js'
import { readStageRecords } from './stage-records.js'

const PAQAD_NOT_AVAILABLE = 'Paqad status not available'
const chapters = ['discover', 'build', 'see', 'ship', 'live'] as const

/** What the band reads: Baori's state, the bundled Paqad's stage records and the keep-awake record. */
export interface BandInput {
  readonly root: string
  readonly now: Date
  /** This boot's id: a process of another boot never counts as alive (I13). */
  readonly bootId: string
  /** True when a process with this pid is running. */
  readonly isAlive: (pid: number) => boolean
}

export interface BandView {
  readonly lines: readonly string[]
  readonly buttons: readonly BandButton[]
}

/** Text from a file is shown as inert text: control characters, and so escape sequences, are dropped. */
// eslint-disable-next-line no-control-regex -- matching control characters is the point: they are what gets dropped
const inert = (text: string): string => text.replace(/[\u0000-\u001f\u007f-\u009f]/gu, ' ')

async function readState(root: string): Promise<BaoriState | null> {
  try {
    const checked = readBaoriState(
      JSON.parse(await readFile(join(root, '.baori', 'state.json'), 'utf8')),
    )
    return checked.ok ? checked.value : null
  } catch {
    return null
  }
}

const isWorking = (state: BaoriState, input: BandInput): boolean =>
  state.alive.some(
    (entry) =>
      entry.boot_id === input.bootId &&
      Date.parse(entry.expires_at) > input.now.getTime() &&
      input.isAlive(entry.pid),
  )

function strip(chapter: string): string {
  return chapters.map((name) => (name === chapter ? `[${name}]` : name)).join(' > ')
}

/** Waiting on you always wins over working. */
function statusLine(state: BaoriState, working: boolean): string {
  const first = state.waiting[0]
  if (first !== undefined) return `Waiting on you: ${inert(first.text)}`
  if (working) return `Working${state.now === undefined ? '' : `: ${inert(state.now)}`}`
  return 'Idle'
}

function paqadLine(records: readonly PaqadStageRecord[] | null): string {
  const last = records?.at(-1)
  if (records === null || last === undefined) return PAQAD_NOT_AVAILABLE
  return `Build: ${inert(last.stage)}, ${last.outcome} (checks by Paqad)`
}

const refused = (limit: { ok: false } & SeamError): string =>
  `Keep-awake setting refused (${limit.code}). ${limit.next_step}`

/** Reads everything and returns the lines and buttons. A damaged part never stops the others. */
export async function readBand(input: BandInput): Promise<BandView> {
  const [state, records, limit] = await Promise.all([
    readState(input.root),
    readStageRecords(input.root),
    readKeepAwakeLimit(input.root),
  ])
  const lines: string[] = []
  if (state === null) lines.push('Baori status not available')
  else {
    lines.push(`${inert(state.project.name)}: ${strip(state.chapter)}`)
    lines.push(statusLine(state, isWorking(state, input)))
  }
  lines.push(paqadLine(records))
  lines.push(
    ...(limit.ok
      ? await keepAwakeLines(input.root, input.now, limit.limitHours)
      : [refused(limit)]),
  )
  const needsFix = state?.run?.state === 'failed' || records?.at(-1)?.outcome === 'failed'
  return { lines, buttons: buttonsFor(state?.chapter ?? 'discover', needsFix) }
}

/** The band as text: its lines, then the buttons by label. */
export const renderBand = (view: BandView): readonly string[] => [
  ...view.lines,
  `Buttons: ${view.buttons.map((button) => `[${button.label}]`).join(' ')}`,
]
