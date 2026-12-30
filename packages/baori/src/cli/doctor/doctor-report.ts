import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

import {
  checkConnections,
  checkEntries,
  checkPlan,
  walkPlan,
  type Connections,
  type Plan,
} from '@baori/contract'

import { environmentKeys, type Environment } from '../../config.js'
import { registerDrivers } from '../../connections/drivers.js'
import { connectionHealth, type Health } from '../../connections/health.js'
import { pinStates } from '../../connectors/mcp/pin-state.js'
import { refuseBadAccounts } from '../../connectors/package/account/package-account.js'
import {
  asPackageDriver,
  connectorPackages,
  type ConnectorPackage,
} from '../../connectors/package/registry.js'
import { packageSettings } from '../../connectors/package/package-connection.js'
import { asDriver, modelDrivers } from '../../models/registry.js'
import { doctorBadFile, doctorNoBuild } from '../../errors/config/doctor.js'
import { connectionsFile } from '../build/config-files.js'
import { entriesFile, plansFolder } from '../build/plans-folder.js'
import { signedConnections } from '../../webhooks/signing.js'
import type { SignInsLine } from './doctor-signins.js'
import type { StoreLine } from './doctor-store.js'
import { grantedTools, type ToolsAnswer } from './doctor-tools.js'
import type { WebhooksLine } from './doctor-webhooks.js'

/** The version of the doctor's JSON shape, raised when the shape changes. */
const doctorFormat = 1

/** What doctor judges: live readiness by default, or fakes, which only reports. */
type DoctorMode = 'live' | 'fakes'

/** The doctor's answer, the same for its table, its JSON and baori dev. */
export interface DoctorReport {
  readonly doctor: typeof doctorFormat
  readonly mode: DoctorMode
  readonly ready: boolean
  readonly connections: readonly Health[]
  /** The store the guard keeps runs in, when doctor could ask the guard. */
  readonly store?: StoreLine
  /** The guard's answer for each granted tool a live run calls or refuses, when doctor asked it. */
  readonly tools?: ToolsAnswer
  /** Each person sign-in's state and the redirect address to register, when doctor asked the guard. */
  readonly signIns?: SignInsLine
  /** Each signing secret in rotation and each webhook's registration, when the build names a webhook. */
  readonly webhooks?: WebhooksLine
}

/** Where and how to judge: the project, the mode and the environment it reads keys from. */
export interface DoctorAsk {
  readonly root: string
  readonly mode: DoctorMode
  readonly environment: Environment
  readonly store?: StoreLine
  readonly tools?: ToolsAnswer
  readonly signIns?: SignInsLine
  readonly webhooks?: WebhooksLine
}

function parsed(root: string, file: string): unknown {
  try {
    return JSON.parse(readFileSync(join(root, file), 'utf8')) as unknown
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') throw doctorNoBuild()
    throw doctorBadFile(file)
  }
}

/** The compiled connections. A misshapen account is named first, since a new build, the file's own fix, cannot help it. */
function connectionsOf(root: string, packages: readonly ConnectorPackage[]): Connections {
  const file = parsed(root, connectionsFile)
  refuseBadAccounts(file, packages)
  const checked = checkConnections(file)
  if (!checked.ok) throw doctorBadFile(connectionsFile)
  return checked.value
}

/** The connections a plan's knowledge sources name: read at the guard with their key, so granted like a signed one. */
function sourceConnections(plan: Plan): string[] {
  const names: string[] = []
  walkPlan(plan, (step) => {
    if (step.kind !== 'knowledge') return
    for (const source of step.sources ?? [])
      if (source.kind === 'connection' && source.connection !== undefined)
        names.push(source.connection)
  })
  return names
}

function grantedIn(root: string): Set<string> {
  const names = readdirSync(join(root, plansFolder), { withFileTypes: true })
    .filter((entry) => entry.isFile() && entry.name.endsWith('.json'))
    .map((entry) => `${plansFolder}/${entry.name}`)
  return new Set(
    names.flatMap((file) => {
      const checked = checkPlan(parsed(root, file))
      if (!checked.ok) throw doctorBadFile(file)
      const granted = (checked.value.connections ?? []).map((grant) => grant.split(':')[0] ?? grant)
      return [...granted, ...sourceConnections(checked.value)]
    }),
  )
}

function signedIn(root: string): Set<string> {
  if (!existsSync(join(root, entriesFile))) return new Set()
  const checked = checkEntries(parsed(root, entriesFile))
  if (!checked.ok) throw doctorBadFile(entriesFile)
  return signedConnections(checked.value)
}

/** Judges every compiled connection; ready unless live mode finds a granted connection grey. */
export function doctorReport(ask: DoctorAsk): DoctorReport {
  const { root, mode, environment, store } = ask
  registerDrivers(modelDrivers(root).map(asDriver))
  const packages = connectorPackages(root)
  registerDrivers(packages.map(({ block }) => asPackageDriver(packageSettings(block))))
  const connections = connectionsOf(root, packages)
  const granted = grantedIn(root)
  const present = environmentKeys(root, environment)
  const pins = pinStates(root, connections)
  const signed = signedIn(root)
  const helps = new Map(
    packages.flatMap(({ name, block }) =>
      block.test_key_help === undefined
        ? []
        : [block.driver, name].map((key) => [key, block.test_key_help ?? ''] as const),
    ),
  )
  const rows = connectionHealth(connections, { granted, present, pins, signed, helps })
  const blocked = rows.some((row) => row.granted && row.state === 'grey') || store?.ok === false
  const ready = mode === 'fakes' || !blocked
  const tools = ask.tools && grantedTools(ask.tools, granted)
  return {
    doctor: doctorFormat,
    mode,
    ready,
    connections: rows,
    ...(store && { store }),
    ...(tools && { tools }),
    ...(ask.signIns && { signIns: ask.signIns }),
    ...(ask.webhooks && { webhooks: ask.webhooks }),
  }
}
