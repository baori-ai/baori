/**
 * The app guard (issue 195): a hook before each file, search and shell call. It works only in a session that was opened
 * outside a Baori app whose host settings are inside the app folder. Such a session has none of that protection, so a
 * call that names the app folder is refused with the folder to open, and a search that also reads files git ignores is
 * refused while a saved case exists. Everywhere else, and for the team's own code, it refuses nothing.
 */
import type { Readable, Writable } from 'node:stream'

import type { HookOutcome } from '../scrub-hook.js'
import { searchTool, throughIgnored } from './guarded-searches.js'
import { foldersOf, lineOf, namedIn, onlyMoves } from './named.js'
import { placeOf, Reach } from './reach.js'
import { closed, refuse, unread } from './refusals.js'
import { readToolCall, type ToolCall } from './tool-call.js'

/**
 * The search tools of a host that a dated try has shown to read files git ignores (AC-93). The tries are in
 * docs/design/spike-s1-sandbox.md; none of them is done yet, so none is named.
 */
export const TOOLS_READING_IGNORED: readonly string[] = []

/** Where the hook runs, and what the host says of its session. */
export interface GuardSettings {
  /** The folder the hook runs in, for a call that names none. */
  readonly cwd: string
  /** The folder the session was opened in, when the host gives it beside the call: a shell call can move the other one. */
  readonly projectDir?: string | undefined
  readonly readingIgnored?: readonly string[]
}

/** What is said of a shell command: it runs in the app, it names it, or it searches through its ignored files. */
function shell(command: string, cwd: string, reach: Reach): string | undefined {
  const line = lineOf(command, cwd)
  const folders = foldersOf(line, cwd)
  const here = line.every(onlyMoves) ? undefined : reach.at('.', cwd)
  const named = here ?? namedIn(line, folders, reach)
  return named === undefined
    ? throughIgnored(line, reach, { text: command, all: folders })
    : closed(named)
}

/** Why a call is refused, or nothing. */
function refusalOf(call: ToolCall, settings: GuardSettings, reach: Reach): string | undefined {
  const session = call.cwd ?? settings.cwd
  const { asked, workdir } = call
  const cwd = workdir?.startsWith('/') === true ? workdir : placeOf(`${session}/${workdir ?? '.'}`)
  if (asked.kind === 'shell') return shell(asked.command, cwd, reach)
  if (asked.kind === 'search') {
    const reads = (settings.readingIgnored ?? TOOLS_READING_IGNORED).includes(call.tool)
    return searchTool(asked, cwd, { reach, reads })
  }
  const named = asked.paths.map((path) => reach.at(path, cwd)).find((one) => one !== undefined)
  return named === undefined ? undefined : closed(named)
}

/** Whether the guard works in a session opened in a folder. When that cannot be told, it does. */
function worksIn(opened: string): boolean {
  try {
    return new Reach(opened).below(opened).length > 0
  } catch {
    return true
  }
}

/**
 * Decides one call from the hook input. It always ends in an answer and never in a crash, which a host would take as a
 * yes: a call it cannot read, and a fault inside, are refused in a session the guard works in.
 */
export function appGuard(stdin: string, settings: GuardSettings): HookOutcome {
  let why: string | undefined
  try {
    const call = readToolCall(stdin)
    const opened = settings.projectDir ?? call?.cwd ?? settings.cwd
    if (call === undefined) why = worksIn(opened) ? unread : undefined
    else why = refusalOf(call, settings, new Reach(opened))
  } catch {
    why = worksIn(settings.projectDir ?? settings.cwd) ? unread : undefined
  }
  return why === undefined ? { stdout: '', code: 0 } : refuse(why)
}

/** Runs the guard over a stdin stream and writes its answer. The plugin wiring calls this. */
export async function runAppGuard(
  stdin: Readable,
  stdout: Pick<Writable, 'write'>,
  settings: GuardSettings,
): Promise<number> {
  const chunks: Buffer[] = []
  for await (const chunk of stdin) chunks.push(Buffer.from(chunk as Uint8Array))
  const outcome = appGuard(Buffer.concat(chunks).toString('utf8'), settings)
  if (outcome.stdout !== '') stdout.write(outcome.stdout)
  return outcome.code
}
