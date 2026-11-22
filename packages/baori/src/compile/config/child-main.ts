import { join } from 'node:path'
import { pathToFileURL } from 'node:url'

import type { Approvers, Connections, SignInConfig, StoreChoice } from '@baori/contract'

import {
  badConnectionName,
  connectionFileShape,
  connectionsOutsideFile,
  duplicateConnection,
} from '../../errors/config/connections.js'
import { takeApprovers, type ApproverSpecs } from '../../approvers/define-approvers.js'
import { takeStore } from '../../store/define-store.js'
import { takeSignIn } from '../../signin/define-signin.js'
import { takeHomesAndSettings, type HomesAndSettings } from './homes-and-settings.js'
import { keysOf } from './keys-of.js'
import { pick, type Picked } from './pick.js'
import { projectConfigFile, readProjectConfig } from './project-config.js'
import type { BaoriConfig } from '../../project/define-config.js'
import { compileConnections, type Declared } from '../../connections/compile-connections.js'
import { takeConnections } from '../../connections/define-connections.js'
import { openConfig, takeReads } from '../../connections/env.js'
import { registerDrivers } from '../../connections/drivers.js'
import { modelsOutsideFile } from '../../errors/config/models.js'
import { takeModels, type ModelSpecs } from '../../models/define-models.js'
import { asPackageDriver } from '../../connectors/package/registry.js'
import type { PackageDriverSpec } from '../../connectors/package/package-connection.js'
import { asDriver, type ModelDriver } from '../../models/registry.js'

/** What the parent asks: the project and the files of config/ in order. */
export interface ConfigRequest {
  readonly root: string
  readonly files: readonly string[]
  readonly drivers?: readonly ModelDriver[]
  /** The driver ids of the connector packages the project depends on. */
  readonly connectors?: readonly PackageDriverSpec[]
}

/** An env key and who reads it: connection names, or the config file for a key read elsewhere. */
export interface KeyOwners {
  readonly key: string
  readonly owners: readonly string[]
}

/** The compiled config: the connections file and every env key named in config/. */
export interface ConfigCompiled extends HomesAndSettings {
  readonly connections: Connections
  readonly keys: readonly KeyOwners[]
  readonly models?: ModelSpecs
  /** The approvers config/approvers.ts declared, compiled once the packages are known. */
  readonly approvers?: ApproverSpecs
  /** The compiled .baori/approvers.json, filled in by the parent. */
  readonly compiledApprovers?: Approvers
  /** What config/store.ts declared, checked once the connections are known. */
  readonly store?: unknown
  /** The compiled .baori/store.json, filled in by the parent. */
  readonly compiledStore?: StoreChoice
  /** The compiled .baori/signin.json, from config/signin.ts. */
  readonly signIn?: SignInConfig
  /** The config export of baori.config.ts, read here with no environment. */
  readonly project?: BaoriConfig
}

/** Why the child stopped: the file, and the catalog code when the framework raised it. */
interface ConfigProblem {
  readonly file: string
  readonly code?: string
  readonly message: string
}

/** The child's answer: the compiled config, or the first problem. */
export type ConfigAnswer =
  { readonly compiled: ConfigCompiled } | { readonly problem: ConfigProblem }

const NAME = /^[a-z][a-z0-9-]*$/u
const FOLDER = 'config/connections/'
const MODELS = 'config/models.ts'

const holdsConnections = (file: string): boolean =>
  file === 'config/connections.ts' || file.startsWith(FOLDER)

interface Loaded extends HomesAndSettings {
  readonly declared: Declared[]
  readonly others: readonly [string, string][]
  readonly models?: ModelSpecs
  readonly approvers?: ApproverSpecs
  readonly store?: unknown
  readonly signIn?: SignInConfig
}

async function loadOne(root: string, file: string): Promise<Loaded> {
  await import(pathToFileURL(join(root, file)).href)
  const calls = takeConnections()
  const models = takeModels()
  const approvers = takeApprovers(file)
  const store = takeStore(file)
  const signIn = takeSignIn(file)
  const declaredHere = takeHomesAndSettings(file)
  const reads = takeReads().map(({ key }): [string, string] => [key, file])
  if (models.length > 0 && file !== MODELS) throw modelsOutsideFile(file)
  if (!holdsConnections(file)) {
    if (calls.length > 0) throw connectionsOutsideFile(file)
    const merged = Object.assign({}, ...models) as ModelSpecs
    return {
      declared: [],
      others: reads,
      models: merged,
      ...(approvers && { approvers }),
      ...(store !== undefined && { store }),
      ...(signIn && { signIn }),
      ...declaredHere,
    }
  }
  const entries = calls.flatMap((call) => Object.entries(call))
  if (file.startsWith(FOLDER) && entries.length !== 1) {
    throw connectionFileShape(file, entries.length)
  }
  const declared = entries.map(([connection, spec]) => ({ file, connection, spec }))
  return { declared, others: [] }
}

function checkNames(declared: readonly Declared[]): void {
  const seen = new Map<string, string>()
  for (const { file, connection } of declared) {
    if (!NAME.test(connection)) throw badConnectionName(file, connection)
    const first = seen.get(connection)
    if (first !== undefined) throw duplicateConnection(connection, [first, file])
    seen.set(connection, file)
  }
}

function problemOf(file: string, error: unknown): ConfigProblem {
  const message = error instanceof Error ? error.message : String(error)
  const code: unknown =
    typeof error === 'object' && error !== null ? Reflect.get(error, 'code') : undefined
  return typeof code === 'string' ? { file, code, message } : { file, message }
}

/** The child's work: open env(), load every config file in order, compile, give JSON. */
export async function runConfigChild(request: ConfigRequest): Promise<string> {
  openConfig()
  registerDrivers((request.drivers ?? []).map(asDriver))
  registerDrivers((request.connectors ?? []).map(asPackageDriver))
  let models: ModelSpecs | undefined
  let picked: Picked = {}
  const declared: Declared[] = []
  const others: [string, string][] = []
  let file = 'config/'
  try {
    for (file of request.files) {
      const loaded = await loadOne(request.root, file)
      declared.push(...loaded.declared)
      if (file === MODELS) models = loaded.models
      picked = pick(picked, loaded)
      others.push(...loaded.others)
    }
    file = projectConfigFile
    const project = await readProjectConfig(request.root)
    file = 'config/'
    checkNames(declared)
    const connections = compileConnections(declared)
    const keys = keysOf(connections, others)
    const compiled = {
      connections,
      keys,
      ...(models && { models }),
      ...picked,
      ...(project && { project }),
    }
    const answer: ConfigAnswer = { compiled }
    return JSON.stringify(answer)
  } catch (error) {
    const answer: ConfigAnswer = { problem: problemOf(file, error) }
    return JSON.stringify(answer)
  }
}
