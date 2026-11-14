import { spawnSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { connectionsFile, toolsFile } from '../build/config-files.js'
import { buildGuard } from '../guard-process.js'
import type { Io } from '../io.js'

/** What the guard says of one API description or package tool: live-callable, or its refusal. */
export interface ToolLine {
  readonly tool: string
  readonly live: boolean
  readonly hosts?: readonly string[]
  readonly refused?: string
}

/** What the guard answered: each tool, or why it could not say. */
export interface ToolsAnswer {
  readonly tools: readonly ToolLine[]
  readonly unread?: string
}

/** Reads what a built guard says of a project's tools. */
export type ToolsReader = (root: string, binary: string) => ToolsAnswer

/** The arguments `guard tools` reads a project's compiled connections and tools with. */
export const toolsArgs = (root: string): string[] => [
  'tools',
  '--connections',
  join(root, connectionsFile),
  '--tools',
  join(root, toolsFile),
]

/**
 * Asks the guard, never working it out here, which tools a live run calls: runs guard tools and
 * gives its answer. When the guard cannot answer, the answer says why and lists no tool.
 */
export const guardTools: ToolsReader = (root, binary) => {
  const run = spawnSync(binary, toolsArgs(root), { cwd: root, encoding: 'utf8' })
  if (run.status === 0) return JSON.parse(run.stdout) as ToolsAnswer
  const said = run.stderr.trim().split('\n')[0] ?? ''
  return { tools: [], unread: said === '' ? `it stopped with status ${String(run.status)}` : said }
}

/** The answer for the tools of the granted connections only. */
export function grantedTools(answer: ToolsAnswer, granted: ReadonlySet<string>): ToolsAnswer {
  const tools = answer.tools.filter(({ tool }) => granted.has(tool.split('/')[0] ?? tool))
  return { ...answer, tools }
}

/** The tools rows of doctor and dev --live: a dot per granted tool, its hosts or its refusal. */
export function toolRows({ tools, unread }: ToolsAnswer): string[] {
  const head = 'Tools, as the guard calls them in a live run:'
  if (unread !== undefined) return [head, `○ not read  guard tools could not say: ${unread}`]
  if (tools.length === 0) return []
  return [
    head,
    ...tools.map(({ tool, live, hosts, refused }) =>
      live
        ? `● live-callable  ${tool} (reaches ${(hosts ?? []).join(', ')})`
        : `○ not live-callable  ${tool}: ${refused ?? 'the guard gave no reason'}`,
    ),
  ]
}

/** Builds the guard in a scratch folder and asks it which tools a live run calls, for doctor. */
export async function builtGuardTools(root: string): Promise<ToolsAnswer> {
  const scratch = mkdtempSync(join(tmpdir(), 'baori-doctor-'))
  try {
    return guardTools(root, await buildGuard({ scratch }))
  } catch (error) {
    return { tools: [], unread: error instanceof Error ? error.message : String(error) }
  } finally {
    rmSync(scratch, { recursive: true, force: true })
  }
}

/** Prints, at the start of dev --live with live tools on, the guard's answer for each granted tool. */
export function printLiveTools(
  io: Io,
  binary: string,
  { root, granted }: { readonly root: string; readonly granted: readonly string[] },
): void {
  const answer = grantedTools(guardTools(root, binary), new Set(granted))
  for (const line of toolRows(answer)) io.out(line)
}
