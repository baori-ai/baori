import { join } from 'node:path'
import { pathToFileURL } from 'node:url'

import type { ConnectorTool } from '@baori/contract'

import { fakeMissing, farSideFailed } from '../../errors/connectors/packages.js'
import { isObject } from '../openapi/schema.js'
import { toolsOfPackage } from '../package/package-tools.js'
import { connectorPackages, type ConnectorPackage } from '../package/registry.js'

/** The tool a call names: its grant name, its own name and what the build compiled for it. */
export interface Called {
  readonly name: string
  readonly part: string
  readonly tool: ConnectorTool
  readonly input: unknown
}

function packageOf(root: string, { name, tool }: Called): ConnectorPackage | undefined {
  return connectorPackages(root).find((pack) =>
    toolsOfPackage(tool.connection, pack).some(
      ([grant, made]) => grant === name && made.hash === tool.hash,
    ),
  )
}

function refused(pack: ConnectorPackage, called: Called, output: unknown): void {
  const failed = pack.block.tools[called.part]?.failed
  if (failed === undefined || !isObject(output)) return
  if (output[failed.field] !== failed.equals) return
  throw farSideFailed(called.name, output[failed.reason])
}

/**
 * Answers a tool of a connector package on fakes, from the fake module the package names. The
 * package is found by the tool's name and hash among the packages the project depends on, since
 * this process may not read the compiled connections. The fake is given the input and nothing
 * else: no key value is in this process. An answer the tool declares as a failure of the far side
 * is a stated failure and never an output.
 */
export async function packageAnswer(root: string, called: Called): Promise<unknown> {
  const pack = packageOf(root, called)
  if (pack === undefined) throw fakeMissing(called.tool.connection, called.part)
  const file = pathToFileURL(join(pack.folder, pack.block.fake)).href
  const loaded = (await import(file)) as { default?: unknown }
  const answer = isObject(loaded.default) ? loaded.default[called.part] : undefined
  if (typeof answer !== 'function') throw fakeMissing(pack.name, called.part)
  const output: unknown = await (answer as (input: unknown) => unknown)(called.input)
  refused(pack, called, output)
  return output
}
