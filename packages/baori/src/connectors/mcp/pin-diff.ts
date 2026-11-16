import type { PinnedTool, PinnedTools } from '@baori/contract'

import { visible } from '../../errors/connectors/names.js'
import { canonicalJson } from '../tool-hash.js'
import { grantName } from '../tool-name.js'

/** One difference between the pin and the server's list. */
export interface PinChange {
  readonly tool: string
  readonly kind: 'added' | 'removed' | 'changed'
  readonly lines: readonly string[]
}

/** The tools a change matters most for: those marked read and those an agent is granted. */
export interface Marks {
  readonly read: ReadonlySet<string>
  readonly granted: ReadonlySet<string>
}

const same = (a: unknown, b: unknown): boolean => canonicalJson({ a }) === canonicalJson({ a: b })

function changedLines(before: PinnedTool, after: PinnedTool): string[] {
  const lines: string[] = []
  if (before.name !== after.name) {
    lines.push(`name was ${visible(before.name)}`, `name is  ${visible(after.name)}`)
  }
  if (before.description !== after.description) {
    lines.push(`description was ${visible(before.description)}`)
    lines.push(`description is  ${visible(after.description)}`)
  }
  if (!same(before.input, after.input)) lines.push('input schema changed')
  if (!same(before.output, after.output)) lines.push('output schema changed')
  return lines
}

const byTool = (pin: PinnedTools): Map<string, PinnedTool> =>
  new Map(pin.tools.map((tool) => [tool.tool, tool]))

const marking = (pin: PinnedTools, tool: string): string | undefined =>
  pin.read === undefined ? undefined : pin.read.includes(tool) ? 'read' : 'write'

function markLines(pinned: PinnedTools, fetched: PinnedTools, tool: string): string[] {
  const [was, is] = [marking(pinned, tool), marking(fetched, tool)]
  return was === is ? [] : [`marked ${String(was)} was`, `marked ${String(is)} is`]
}

/** Every difference between the committed pin and the list the server gives now, sorted by tool. */
export function diffPins(pinned: PinnedTools, fetched: PinnedTools): PinChange[] {
  const before = byTool(pinned)
  const after = byTool(fetched)
  const names = [...new Set([...before.keys(), ...after.keys()])].sort()
  return names.flatMap((tool): PinChange[] => {
    const was = before.get(tool)
    const is = after.get(tool)
    if (was === undefined) return [{ tool, kind: 'added', lines: [] }]
    if (is === undefined) return [{ tool, kind: 'removed', lines: [] }]
    const lines = [...changedLines(was, is), ...markLines(pinned, fetched, tool)]
    return lines.length === 0 ? [] : [{ tool, kind: 'changed', lines }]
  })
}

function marked(tool: string, marks: Marks): string {
  const notes = [
    ...(marks.read.has(tool) ? ['marked read'] : []),
    ...(marks.granted.has(tool) ? ['granted to an agent'] : []),
  ]
  return notes.length === 0 ? '' : ` (${notes.join(', ')})`
}

/**
 * The diff as lines a person judges: each tool added, removed or changed, with the old and new
 * description in visible form, and a note on every tool that is marked read or granted.
 */
export function diffLines(
  connection: string,
  changes: readonly PinChange[],
  marks: Marks,
): string[] {
  return changes.flatMap(({ tool, kind, lines }) => [
    `${grantName(connection, tool)} ${kind}${marked(tool, marks)}`,
    ...lines.map((line) => `  ${line}`),
  ])
}
