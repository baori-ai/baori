import { badToolName, toolNameClash } from '../errors/connectors/names.js'

const SERVER_NAME = /^[A-Za-z0-9_-]{1,64}$/u
const TOOL = /^[a-z][a-z0-9-]*$/u

function kebab(name: string): string {
  return name
    .replace(/([a-z0-9])([A-Z])/gu, '$1-$2')
    .replace(/_/gu, '-')
    .toLowerCase()
    .replace(/-{2,}/gu, '-')
    .replace(/^-|-$/gu, '')
}

/**
 * The tool name of one name a server gave, in kebab case. A name outside letters, digits,
 * underscore and hyphen, over 64 characters, or with no letter to start on stops the build before
 * it becomes a grant, a type or part of a file.
 */
export function toolNameOf(connection: string, name: unknown): string {
  if (typeof name !== 'string' || !SERVER_NAME.test(name)) throw badToolName(connection, name)
  const tool = kebab(name)
  if (!TOOL.test(tool)) throw badToolName(connection, name)
  return tool
}

/** The tool name of every name of one server, by the server's name. Two that end the same stop. */
export function toolNames(connection: string, names: readonly unknown[]): Map<string, string> {
  const taken = new Map<string, string>()
  const tools = new Map<string, string>()
  for (const name of names) {
    const tool = toolNameOf(connection, name)
    const first = taken.get(tool)
    if (first !== undefined) throw toolNameClash(connection, [first, String(name)], tool)
    taken.set(tool, String(name))
    tools.set(String(name), tool)
  }
  return tools
}

/** The name a tool is granted and used by: the connection, a slash, the tool. */
export function grantName(connection: string, tool: string): string {
  return `${connection}/${tool}`
}
