import { parseArgs } from 'node:util'

import { badFlag } from '../../errors/cli.js'
import type { Confirm } from '../connections/confirm.js'
import { guardHeaders as headersOf, sentenceIn } from '../guard/guard-call.js'
import type { Io } from '../io.js'
import { reportLines, type SyncReport } from './sync-report.js'

/** The set to sync, the guard that keeps it, the key that may reach it, and whether the go-ahead is given now. */
export interface SyncFlags {
  readonly set: string
  readonly url: string
  readonly key?: string
  readonly yes: boolean
}

interface ReRead {
  readonly from: string
  readonly to: string
}

interface Planned {
  readonly report: SyncReport
  readonly token: string
  readonly reRead?: ReRead
}

interface Applied {
  /** The run the sync was recorded as, agent knowledge:<set>, when the guard keeps runs. */
  readonly run?: string
  readonly switched?: boolean
  readonly applied: {
    readonly Documents: number
    readonly Embedded: number
    readonly Waiting: number
    readonly Removed: number
    readonly Outcome: string
  }
}

/** The usage of baori knowledge:sync, for its refusals and its help. */
export const usage =
  'baori knowledge:sync <set> --url <the guard baori dev printed> [--key <an operator key>] [--yes]'

/** The lines that say a sync re-reads its set because the set's embedding model changed. */
function reReadLines(set: string, reRead: ReRead | undefined): string[] {
  if (reRead === undefined) return []
  return [
    `Re-read of ${set}: its vectors were made with ${reRead.from} and it is pinned to ${reRead.to}, so every ` +
      `document is read again under ${reRead.to}. Searches keep the old vectors until the re-read is complete.`,
  ]
}

/** The set and the guard a knowledge:sync was given. */
export function syncFlagsOf(args: readonly string[]): SyncFlags {
  const options = {
    url: { type: 'string' },
    key: { type: 'string' },
    yes: { type: 'boolean' },
  } as const
  const parsed = parseArgs({ args: [...args], options, allowPositionals: true, strict: false })
  const unknown = Object.keys(parsed.values).find((name) => !(name in options))
  if (unknown !== undefined) throw badFlag(`baori knowledge:sync has no flag --${unknown}`, usage)
  const [set, ...more] = parsed.positionals
  if (set === undefined) throw badFlag('baori knowledge:sync needs the knowledge set', usage)
  if (more.length > 0) throw badFlag('baori knowledge:sync takes one knowledge set', usage)
  const { url, key, yes } = parsed.values
  if (typeof url !== 'string') throw badFlag('baori knowledge:sync needs --url', usage)
  return { set, url, yes: yes === true, ...(typeof key === 'string' ? { key } : {}) }
}

interface Asking {
  readonly flags: SyncFlags
  readonly io: Io
}

async function ask<T>(asking: Asking, step: string, body: object): Promise<T | undefined> {
  const { flags, io } = asking
  const answer = await fetch(new URL(`/api/knowledge/sync/${step}`, flags.url), {
    method: 'POST',
    headers: headersOf(flags.key),
    body: JSON.stringify({ set: flags.set, ...body }),
  })
  const read: unknown = await answer.json()
  if (!answer.ok) {
    io.err(sentenceIn(read) ?? `The guard answered ${String(answer.status)}.`)
    return undefined
  }
  return read as T
}

async function goAheadOf(
  report: SyncReport,
  asking: Asking,
  confirm: Confirm | undefined,
): Promise<boolean> {
  const { flags, io } = asking
  if (report.embedding === undefined || report.toEmbed === 0 || flags.yes) return true
  if (confirm === undefined) {
    io.out(
      'No terminal to ask and no --yes: the documents are read in for search by words and nothing is embedded. ' +
        'Run again with --yes to make the embeddings.',
    )
    return false
  }
  return confirm(`Make ${String(report.toEmbed)} embeddings at the cost above?`)
}

/**
 * baori knowledge:sync: asks the guard for the sync report and prints it before any spend, then applies it. The
 * embeddings are made only with the go-ahead, at the terminal or by --yes; a declined sync still reads the documents
 * in for search by words. Only the dev key in fakes mode or an operator key reaches the guard's sync.
 */
export async function syncCommand(
  flags: SyncFlags,
  io: Io,
  confirm: Confirm | undefined,
): Promise<number> {
  const asking = { flags, io }
  const planned = await ask<Planned>(asking, 'plan', {})
  if (planned === undefined) return 1
  for (const line of [...reReadLines(flags.set, planned.reRead), ...reportLines(planned.report)])
    io.out(line)
  const goAhead = await goAheadOf(planned.report, asking, confirm)
  const applied = await ask<Applied>(asking, 'apply', { token: planned.token, goAhead })
  if (applied === undefined) return 1
  const done = applied.applied
  io.out(
    `Synced ${flags.set} (${done.Outcome}): ${String(done.Documents)} documents read in, ` +
      `${String(done.Removed)} removed, ${String(done.Embedded)} passages embedded, ${String(done.Waiting)} waiting.` +
      (applied.run === undefined ? '' : ` Run ${applied.run}.`),
  )
  if (planned.reRead !== undefined) {
    io.out(
      applied.switched === true
        ? `Switched ${flags.set} to ${planned.reRead.to}: searches now read the new vectors.`
        : `The re-read of ${flags.set} is not complete; the next sync resumes it.`,
    )
  }
  return 0
}
