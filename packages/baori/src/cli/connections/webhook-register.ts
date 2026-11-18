import { spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { parseEnv } from 'node:util'

import { environmentWith } from '../../config.js'
import { connectionsFile } from '../build/config-files.js'
import type { Io } from '../io.js'
import {
  pasteLines,
  registersByApi,
  webhookAddress,
  type PastedPlan,
  type WebhookPlan,
} from '../../webhooks/registration.js'

/** What `guard webhooks` prints: the vendor's registration state, never a secret. */
export interface WebhookState {
  readonly state: 'registered' | 'drift' | 'missing' | 'refused' | 'failed'
  readonly missing?: readonly string[]
  readonly oldAddress?: string
  readonly scope?: string
  readonly status?: number
  readonly reason?: string
  readonly created?: boolean
  readonly updated?: boolean
  readonly stored?: boolean
}

/** Runs one `guard webhooks` verb for one plan at its public address. */
export type WebhookGuard = (
  verb: 'register' | 'state',
  plan: WebhookPlan,
  address: string,
) => WebhookState

/** The project's env file, where a secret the vendor issues is kept. */
const envFile = '.env'

function projectEnvironment(root: string): NodeJS.ProcessEnv {
  try {
    return { ...parseEnv(readFileSync(join(root, envFile), 'utf8')), ...environmentWith({}) }
  } catch {
    return environmentWith({})
  }
}

/**
 * Asks a built guard binary, which signs each call with the connection's credential and reaches only its hosts, so
 * TypeScript never holds the credential or a secret the vendor issues. A guard that stops answers failed.
 */
export const webhookGuard =
  (binary: string, root: string): WebhookGuard =>
  (verb, plan, address) => {
    const key = plan.secretKey === undefined ? [] : ['--secret-key', plan.secretKey]
    const args = [
      'webhooks',
      verb,
      '--connections',
      join(root, connectionsFile),
      '--connection',
      plan.connection,
      '--address',
      address,
      '--events',
      plan.events.join(','),
      '--recipe',
      JSON.stringify(plan.registration?.api ?? {}),
      '--env-file',
      join(root, envFile),
      ...key,
    ]
    const run = spawnSync(binary, args, {
      cwd: root,
      encoding: 'utf8',
      env: projectEnvironment(root),
    })
    if (run.status !== 0) {
      const first = run.stderr.trim().split('\n')[0] ?? ''
      return { state: 'failed', reason: first === '' ? 'the guard stopped' : first }
    }
    return JSON.parse(run.stdout) as WebhookState
  }

function keptLine(plan: PastedPlan, state: WebhookState): string[] {
  if (state.stored !== true || plan.secretKey === undefined) return []
  const key = plan.secretKey
  return [
    `  The vendor issued a new signing secret, kept in .env as ${key}; any value it held moved to ${key}_PREVIOUS. Restart the guard to read it, and unset ${key}_PREVIOUS once the vendor signs with the new one.`,
  ]
}

/** Prints each line on standard out. */
export function printLines(io: Io, lines: readonly string[]): void {
  for (const line of lines) io.out(line)
}

function driftLine(state: WebhookState): string {
  const missing = state.missing ?? []
  const parts = [
    ...(missing.length === 0 ? [] : [`missing ${missing.join(', ')}`]),
    ...(state.oldAddress === undefined ? [] : [`sent to the old address ${state.oldAddress}`]),
  ]
  return `webhook drift, ${parts.join(' and ')}.`
}

function unheldLine(state: WebhookState): string {
  if (state.state === 'missing') return 'webhook not registered.'
  if (state.state === 'refused')
    return `the vendor refused the webhook registration; the connection's credential needs ${state.scope ?? 'another scope'}. Nothing was saved.`
  return `the webhook registration failed, ${state.reason ?? 'with no answer'}. Nothing was saved.`
}

/** The lines that show a plan's registration state, with the exact address and events to paste when it is not held. */
export function stateLines(plan: PastedPlan, state: WebhookState, publicAddress: string): string[] {
  const { connection } = plan
  if (state.state === 'registered')
    return [
      `● ${connection}: webhook registered at ${webhookAddress(publicAddress, plan)}`,
      ...keptLine(plan, state),
    ]
  const fix = `Run baori connect ${connection} --console ${publicAddress} to register it.`
  if (state.state === 'drift') return [`○ ${connection}: ${driftLine(state)} ${fix}`]
  return [`○ ${connection}: ${unheldLine(state)} ${fix}`, ...pasteLines(plan, publicAddress)]
}

/** The webhooks baori connect registers: the build's plans for the connection and the guard's public address. */
export interface WebhookAsk {
  readonly plans: readonly WebhookPlan[]
  readonly publicAddress: string | undefined
}

/**
 * baori connect for a connection whose webhook the build names: it registers each through the vendor's API where the
 * package declares one, and otherwise prints the exact address and events to paste. Exit 1 when a registration it
 * tried is not held, or when no public address is named.
 */
export function connectWebhooks(asked: WebhookAsk, io: Io, ask: WebhookGuard): number {
  const { plans, publicAddress } = asked
  if (publicAddress === undefined) {
    io.err(
      `Name the guard's public address the vendor sends to with --console, such as baori connect ${plans[0]?.connection ?? ''} --console https://guard.example.com.`,
    )
    for (const plan of plans) printLines(io, pasteLines(plan, undefined))
    return 1
  }
  let held = true
  for (const plan of plans) {
    if (!registersByApi(plan)) {
      printLines(io, pasteLines(plan, publicAddress))
      continue
    }
    const state = ask('register', plan, webhookAddress(publicAddress, plan))
    printLines(io, stateLines(plan, state, publicAddress))
    held &&= state.state === 'registered'
  }
  return held ? 0 : 1
}
