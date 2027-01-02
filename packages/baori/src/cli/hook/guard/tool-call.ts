/** Reads what Claude Code and Codex send a hook before a tool call, as the files, searches and commands it asks for. */

/** What one tool call asks for. */
export type Asked =
  | { readonly kind: 'files'; readonly paths: readonly string[] }
  | {
      readonly kind: 'search'
      readonly start: string
      /** The globs that choose the files; those that start with "!" leave files out. */
      readonly globs: readonly string[]
      /** What the files are searched for; undefined for a tool that only lists them. */
      readonly words: string | undefined
    }
  | { readonly kind: 'shell'; readonly command: string }

/** One tool call: the tool, the folder it works in and what it asks for. */
export interface ToolCall {
  readonly tool: string
  /** The folder of the session, as the host gives it. */
  readonly cwd: string | undefined
  /** The folder this one call works in, when it names one. */
  readonly workdir: string | undefined
  readonly asked: Asked
}

type Fields = Readonly<Record<string, unknown>>

const isFields = (value: unknown): value is Fields =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const text = (value: unknown): string | undefined =>
  typeof value === 'string' && value !== '' ? value : undefined

const files = (path: string | undefined): Asked | undefined =>
  path === undefined ? undefined : { kind: 'files', paths: [path] }

/** The files an apply_patch of Codex adds, updates, deletes or moves, by the lines that name them. */
function patched({ command, input, patch }: Fields): Asked | undefined {
  const body = text(command) ?? text(input) ?? text(patch) ?? ''
  const named = /^\*\*\* (?:(?:Add|Update|Delete) File|Move to):[ \t]*(.+?)[ \t]*$/gmu
  const paths = [...body.matchAll(named)].map((one) => one[1] ?? '')
  return paths.length === 0 ? undefined : { kind: 'files', paths }
}

/** A glob list as Claude Code takes it: words or a comma between globs, but not inside braces. */
const globsOf = (glob: string): string[] =>
  glob.split(/\s+|,(?![^{]*\})/u).filter((one) => one !== '')

function asked(tool: string, fields: Fields): Asked | undefined {
  const start = text(fields.path) ?? '.'
  if (tool === 'Grep')
    return {
      kind: 'search',
      start,
      globs: globsOf(text(fields.glob) ?? ''),
      words: text(fields.pattern) ?? '',
    }
  if (tool === 'Glob') {
    const pattern = text(fields.pattern)
    return pattern === undefined
      ? undefined
      : { kind: 'search', start, globs: [pattern], words: undefined }
  }
  if (tool === 'apply_patch') return patched(fields)
  const command = text(fields.command)
  if (command !== undefined) return { kind: 'shell', command }
  return files(text(fields.file_path) ?? text(fields.notebook_path))
}

/** The call in the hook JSON, or nothing when it cannot be read. */
export function readToolCall(stdin: string): ToolCall | undefined {
  let call: unknown
  try {
    call = JSON.parse(stdin)
  } catch {
    return undefined
  }
  if (!isFields(call) || !isFields(call.tool_input)) return undefined
  const tool = text(call.tool_name)
  const what = tool === undefined ? undefined : asked(tool, call.tool_input)
  if (tool === undefined || what === undefined) return undefined
  return { tool, cwd: text(call.cwd), workdir: text(call.tool_input.workdir), asked: what }
}
