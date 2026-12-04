import { readFile } from 'node:fs/promises'
import { join } from 'node:path'

import { readBaoriState, type BaoriState } from '@baori/contract'

import type { SeamError } from '../seams/ai-first.js'
import { setAsideReader } from '../set-aside/reader.js'
import { buttonsFor, type BandButton } from './buttons.js'
import { currentBranch } from './git-branch.js'
import { keepAwakeLines, readKeepAwakeLimit } from './keep-awake.js'
import { paqadLines } from './paqad/estimate-line.js'
import { readPaqadSurface } from './paqad/read-surface.js'
import { inert } from './paqad/text.js'

const chapters = ['discover', 'build', 'see', 'ship', 'live'] as const

/** What the band reads: Baori's state, what Paqad says about the change on this branch and the keep-awake record. */
export interface BandInput {
  readonly root: string
  readonly now: Date
  /** This boot's id: a process of another boot never counts as alive (I13). */
  readonly bootId: string
  /** True when a process with this pid is running. */
  readonly isAlive: (pid: number) => boolean
  /** The git branch of the project; read from .git/HEAD when not given. */
  readonly branch?: string | null
  /** The IANA time zone resume times are shown in; the machine's own when not given. */
  readonly zone?: string
  /** True when baori leave set Baori aside here; read from the committed marker when not given. */
  readonly isSetAside?: (root: string) => Promise<boolean>
}

export interface BandView {
  readonly lines: readonly string[]
  readonly buttons: readonly BandButton[]
}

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

/** First match wins: Waiting on you, then Paused (Paqad's), then Working. */
function statusLine(state: BaoriState, working: boolean, paused: string | undefined): string {
  const first = state.waiting[0]
  if (first !== undefined) return `Waiting on you: ${inert(first.text)}`
  if (paused !== undefined) return paused
  if (working) return `Working${state.now === undefined ? '' : `: ${inert(state.now)}`}`
  return 'Idle'
}

const refused = (limit: { ok: false } & SeamError): string =>
  `Keep-awake setting refused (${limit.code}). ${limit.next_step}`

/** What Paqad adds: its lines, and the Paused line that takes the place of Working when there is one. */
async function paqadPart(
  input: BandInput,
): Promise<{ paused: string | undefined; lines: readonly string[]; failed: boolean }> {
  const branch = input.branch === undefined ? await currentBranch(input.root) : input.branch
  const zone = input.zone ?? Intl.DateTimeFormat().resolvedOptions().timeZone
  const read = await readPaqadSurface(input.root, branch, input.now)
  const lines = paqadLines(read, input.now, zone)
  return {
    paused: lines.find((line) => line.startsWith('Paused')),
    lines,
    failed: read.status === 'ok' && read.value.lastStage?.status === 'failed',
  }
}

/** Reads everything and returns the lines and buttons. A damaged part never stops the others. */
export async function readBand(input: BandInput): Promise<BandView> {
  const aside = input.isSetAside ?? ((root: string) => setAsideReader().isSetAside(root))
  if (await aside(input.root)) {
    const { lines } = await paqadPart(input)
    return { lines, buttons: [] }
  }
  const [state, paqad, limit] = await Promise.all([
    readState(input.root),
    paqadPart(input),
    readKeepAwakeLimit(input.root),
  ])
  const lines: string[] = []
  if (state === null) lines.push('Baori status not available')
  else {
    lines.push(`${inert(state.project.name)}: ${strip(state.chapter)}`)
    lines.push(statusLine(state, isWorking(state, input), paqad.paused))
  }
  lines.push(...paqad.lines.filter((line) => line !== paqad.paused || state === null))
  lines.push(
    ...(limit.ok
      ? await keepAwakeLines(input.root, input.now, limit.limitHours)
      : [refused(limit)]),
  )
  const needsFix = state?.run?.state === 'failed' || paqad.failed
  return { lines, buttons: buttonsFor(state?.chapter ?? 'discover', needsFix) }
}

/** The band as text: its lines, then the buttons by label. */
export const renderBand = (view: BandView): readonly string[] =>
  view.buttons.length === 0
    ? view.lines
    : [...view.lines, `Buttons: ${view.buttons.map((button) => `[${button.label}]`).join(' ')}`]
