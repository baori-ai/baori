import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { parseEnv } from 'node:util'

import type { Environment } from '../../config.js'
import {
  pasteLines,
  registersByApi,
  webhookAddress,
  webhookPlans,
  type PastedPlan,
  type WebhookPlan,
} from '../../webhooks/registration.js'
import { stateLines, webhookGuard, type WebhookState } from '../connections/webhook-register.js'
import { buildGuard } from '../guard-process.js'

/** A signing secret in rotation: its key, and the end date its previous secret is taken until, when one is set. */
interface Rotation {
  readonly key: string
  readonly state: 'rotating' | 'no-end' | 'ended'
  readonly until?: string
}

/** One webhook as doctor shows it: by the vendor's API, with its state when doctor could ask, or by hand. */
interface Registration {
  readonly connection: string
  readonly path: string
  readonly events: readonly string[]
  readonly by: 'api' | 'hand'
  readonly person: boolean
  readonly manual?: string
  readonly state?: WebhookState
}

/** The webhook rows of doctor: the rotations in progress and each webhook's registration. */
export interface WebhooksLine {
  readonly publicAddress?: string
  readonly rotations: readonly Rotation[]
  readonly registrations: readonly Registration[]
}

/** The registration state of each plan the vendor's API registers, by connection and path. */
export type WebhookStates = ReadonlyMap<string, WebhookState>

/** Reads the registration states of the plans given at the public address, from a built guard. */
export type WebhooksReader = (root: string, asked: StatesAsk) => Promise<WebhookStates>

/** The webhooks doctor asks the state of, at the guard's public address. */
export interface StatesAsk {
  readonly plans: readonly WebhookPlan[]
  readonly publicAddress: string
}

const planKey = (plan: WebhookPlan): string => `${plan.connection} ${plan.path}`

/** What doctor's webhook rows are judged from. */
export interface WebhooksAsk {
  readonly root: string
  readonly environment: Environment
  readonly now: Date
  readonly publicAddress?: string
  readonly states?: WebhookStates
}

function valuesOf(root: string, environment: Environment): Environment {
  try {
    return { ...parseEnv(readFileSync(join(root, '.env'), 'utf8')), ...environment }
  } catch {
    return environment
  }
}

/** The end of a rotation, as the guard reads it: an RFC 3339 time or a date at the start of that day in UTC. */
function endOf(text: string): number {
  const at = /^\d{4}-\d{2}-\d{2}$/u.test(text) ? Date.parse(`${text}T00:00:00Z`) : Date.parse(text)
  return Number.isNaN(at) ? -Infinity : at
}

function rotationOf(key: string, values: Environment, now: Date): Rotation | undefined {
  if ((values[`${key}_PREVIOUS`] ?? '') === '') return undefined
  const until = values[`${key}_PREVIOUS_UNTIL`] ?? ''
  if (until === '') return { key, state: 'no-end' }
  return { key, until, state: endOf(until) > now.getTime() ? 'rotating' : 'ended' }
}

/** The webhook rows doctor judges: each secret in rotation and each named webhook's registration. */
export function doctorWebhooks(ask: WebhooksAsk): WebhooksLine | undefined {
  const plans = webhookPlans(ask.root)
  if (plans.length === 0) return undefined
  const values = valuesOf(ask.root, ask.environment)
  const keys = [...new Set(plans.flatMap((plan) => plan.secretKey ?? []))].sort()
  const rotations = keys.flatMap((key) => rotationOf(key, values, ask.now) ?? [])
  const registrations = plans.map((plan): Registration => {
    const state = ask.states?.get(planKey(plan))
    return {
      connection: plan.connection,
      path: plan.path,
      events: plan.events,
      by: registersByApi(plan) ? 'api' : 'hand',
      person: plan.person,
      ...(plan.registration?.manual === undefined ? {} : { manual: plan.registration.manual }),
      ...(state === undefined ? {} : { state }),
    }
  })
  return {
    ...(ask.publicAddress === undefined ? {} : { publicAddress: ask.publicAddress }),
    rotations,
    registrations,
  }
}

function rotationRow(rotation: Rotation): string {
  const { key } = rotation
  if (rotation.state === 'rotating')
    return `○ ${key}: a rotation is in progress; deliveries signed with ${key}_PREVIOUS are taken until ${rotation.until ?? ''}. Unset it once the vendor signs with the new secret.`
  if (rotation.state === 'ended')
    return `○ ${key}: the rotation ended at ${rotation.until ?? ''}; ${key}_PREVIOUS is refused now. Unset ${key}_PREVIOUS and ${key}_PREVIOUS_UNTIL.`
  return `⚠ ${key}: WARNING, ${key}_PREVIOUS is set with no end date, so a delivery signed with the old secret is taken until you unset it. Set ${key}_PREVIOUS_UNTIL to an end date, or unset ${key}_PREVIOUS once the vendor signs with the new secret.`
}

function registrationRows(line: WebhooksLine, registration: Registration): string[] {
  const plan: PastedPlan = {
    ...registration,
    ...(registration.manual === undefined ? {} : { registration: { manual: registration.manual } }),
  }
  const address = line.publicAddress
  if (registration.state !== undefined && address !== undefined)
    return stateLines(plan, registration.state, address)
  if (registration.by === 'api' && !registration.person)
    return [
      `○ ${registration.connection}: webhook ${registration.path} is registered through the vendor's API; run baori connect ${registration.connection} --console <address> on live mode to register it.`,
    ]
  const shown = address === undefined ? registration.path : webhookAddress(address, plan)
  const how =
    registration.by === 'api'
      ? `registered through the vendor's API by baori connect ${registration.connection} --console <address>; doctor checks it on live mode with --console`
      : 'registered by hand in the vendor settings'
  return [`○ ${registration.connection}: webhook ${shown} is ${how}.`, ...pasteLines(plan, address)]
}

/** The webhook rows: each rotation, then each webhook with the exact address and events to paste when not held. */
export function webhookRows(line: WebhooksLine): string[] {
  return [
    'Webhooks:',
    ...line.rotations.map(rotationRow),
    ...line.registrations.flatMap((registration) => registrationRows(line, registration)),
  ]
}

/**
 * Asks a built guard for the state of each webhook the vendor's API registers; none when there is none or the guard
 * cannot be built. The guard signs each call with the connection's credential and reaches only its hosts.
 */
export async function guardWebhooks(
  root: string,
  { plans, publicAddress }: StatesAsk,
  build: typeof buildGuard = buildGuard,
): Promise<WebhookStates> {
  const asked = plans.filter(registersByApi)
  if (asked.length === 0) return new Map()
  const scratch = mkdtempSync(join(tmpdir(), 'baori-doctor-'))
  try {
    const ask = webhookGuard(await build({ scratch }), root)
    return new Map(
      asked.map((plan) => [planKey(plan), ask('state', plan, webhookAddress(publicAddress, plan))]),
    )
  } catch {
    return new Map()
  } finally {
    rmSync(scratch, { recursive: true, force: true })
  }
}
