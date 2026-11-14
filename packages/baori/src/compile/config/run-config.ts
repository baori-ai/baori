import { existsSync } from 'node:fs'
import { extname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

import { connectionsFormat } from '@baori/contract'

import { compileApprovers } from '../../approvers/compile-approvers.js'
import { compileStore } from '../../store/define-store.js'
import { withSpecHosts } from '../../connectors/openapi/hosts.js'
import { connectorPackages, withPackageHosts } from '../../connectors/package/registry.js'
import { packageSettings } from '../../connectors/package/package-connection.js'
import { BuildError } from '../../errors/BuildError.js'
import { catalogCodes, type CatalogCode } from '../../errors/codes.js'
import { configFileFailed } from '../../errors/config/connections.js'
import { sealedReadAllowance } from '../../project/allowance.js'
import { configFilesOf } from '../../project/config-files.js'
import { loadProject } from '../../project/load-project.js'
import { reasonOf } from '../evaluate/child-failure.js'
import { runSealed } from '../sealed/sealed-node.js'
import { modelDrivers } from '../../models/registry.js'
import { withPackageSigning } from '../../webhooks/signing.js'
import type { ConfigAnswer, ConfigCompiled } from './child-main.js'

const childEntry = fileURLToPath(
  new URL(`./child-entry${extname(fileURLToPath(import.meta.url))}`, import.meta.url),
)

/** The config of a project with no config/ folder: no connection and no key. */
export const emptyConfig: ConfigCompiled = {
  connections: { format: connectionsFormat, connections: {} },
  keys: [],
}

const isCode = (code: string | undefined): code is CatalogCode =>
  (catalogCodes as readonly string[]).includes(code ?? '')

async function answerOf(
  root: string,
  files: readonly string[],
  limitMs: number,
): Promise<ConfigAnswer> {
  const connectors = connectorPackages(root).map(({ block }) => packageSettings(block))
  const request = { root, files, drivers: modelDrivers(root), connectors }
  try {
    const allowance = sealedReadAllowance(root)
    const stdout = await runSealed({ root, entry: childEntry, request, limitMs, allowance })
    return JSON.parse(stdout) as ConfigAnswer
  } catch (error) {
    throw configFileFailed(files.join(', '), reasonOf(error, root))
  }
}

/** The compiled config with what the parent fills in: hosts, signing, the store and approvers. */
function completed(root: string, compiled: ConfigCompiled): ConfigCompiled {
  const described = withSpecHosts(root, compiled.connections)
  const packages = connectorPackages(root)
  const hosted = withPackageHosts(described, packages)
  const signed = withPackageSigning(hosted, compiled.keys, packages)
  const stored =
    compiled.store === undefined
      ? {}
      : { compiledStore: compileStore(compiled.store, signed.connections) }
  if (compiled.approvers === undefined) return { ...compiled, ...signed, ...stored }
  const sources = { connections: signed.connections, packages }
  const approvers = compileApprovers(compiled.approvers, sources)
  return { ...compiled, ...signed, ...stored, compiledApprovers: approvers }
}

/**
 * Loads every file of config/ and baori.config.ts once in the sealed child, which sees no
 * environment and cannot read .env, a project with no app/ refused before baori.config.ts runs, and gives the compiled connections and env key names, or stops naming the file. The hosts
 * of an openapi connection are filled in here, from its checked-in description: the child reads no
 * file outside config/.
 */
export async function runConfig(root: string, limitMs = 10_000): Promise<ConfigCompiled> {
  const files = configFilesOf(root)
  const hasConfig = existsSync(join(root, 'baori.config.ts'))
  if (files.length === 0 && !hasConfig) return emptyConfig
  if (hasConfig) await loadProject(root)
  const answer = await answerOf(root, files, limitMs)
  if ('compiled' in answer) return completed(root, answer.compiled)
  const { file, code, message } = answer.problem
  if (isCode(code)) throw new BuildError(code, message)
  const line = message.split('\n')[0] ?? message
  throw configFileFailed(file, code === 'ERR_ACCESS_DENIED' ? `${code}: ${line}` : line)
}
