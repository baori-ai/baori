import { writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'

import { checkConnector } from '@baori/contract'

import { pinText, readPin } from '../../connectors/mcp/pin-file.js'
import { manifestAt } from '../../connectors/package/package-reader.js'
import { answersText, readAnswers } from '../../connectors/recorded.js'
import { badFlag } from '../../errors/cli.js'
import { connectorBlockBad } from '../../errors/connectors/packages.js'
import type { Io } from '../io.js'

/** The usage of baori connections:accept with a package, for its refusals and its help. */
export const usage = 'baori connections:accept <connection> --package <folder>'

/** The arguments with --package <folder> taken out, and the folder it named. */
export function packageFlag(args: readonly string[]): { args: string[]; folder?: string } {
  const at = args.indexOf('--package')
  if (at === -1) return { args: [...args] }
  const folder = args[at + 1]
  if (folder === undefined || folder.startsWith('-'))
    throw badFlag('--package needs a folder', usage)
  return { args: [...args.slice(0, at), ...args.slice(at + 2)], folder }
}

/**
 * Writes the pin and recorded answers of one connection into the package backed by its server, as
 * the package's own: under its driver, in the files its mcp block names. No key is read or written.
 */
export function intoPackage(root: string, connection: string, folder: string): string[] {
  const manifest = manifestAt(join(folder, 'package.json')) as { name?: string; baori?: unknown }
  const checked = checkConnector(manifest.baori)
  const name = manifest.name ?? folder
  if (!checked.ok || checked.value.mcp === undefined) {
    throw connectorBlockBad(name, 'it names no MCP server, so it cannot hold a pin')
  }
  const { driver, mcp } = checked.value
  const said: string[] = []
  const pin = readPin(root, connection)
  if (pin !== undefined) {
    const shipped = {
      format: pin.format,
      connection: driver,
      protocol: pin.protocol,
      tools: pin.tools,
    }
    writeFileSync(join(folder, mcp.pinned), pinText(shipped))
    said.push(`${name}: pinned ${String(pin.tools.length)} tools in ${mcp.pinned}.`)
  }
  const answers = readAnswers(root, connection)
  if (answers !== undefined) {
    writeFileSync(join(folder, mcp.answers), answersText({ ...answers, connection: driver }))
    said.push(`${name}: kept ${String(answers.calls.length)} recorded answers in ${mcp.answers}.`)
  }
  return said
}

/** Runs a connections command, then copies what it pinned or recorded into the package it names. */
export async function withPackage(
  rest: readonly string[],
  io: Io,
  run: (args: string[]) => Promise<number>,
): Promise<number> {
  const { args, folder } = packageFlag(rest)
  const code = await run(args)
  if (code !== 0 || folder === undefined) return code
  for (const line of intoPackage(io.cwd, args[0] ?? '', resolve(io.cwd, folder))) io.out(line)
  return 0
}
