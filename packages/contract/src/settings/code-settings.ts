import { isDeepStrictEqual } from 'node:util'

import { readRelease } from '../pinning/new-contracts.js'
import { digestOf } from '../signing/dsse.js'
import type { Verified } from '../signing/types.js'
import type { Agent, CodeSettings, SettingDeclaration, SettingKey, SettingValue } from '../types.js'
import { checkCodeSettings } from './documents.js'
import { frameworkStart, settingTable } from './declarations.js'

/** The stable code beside each refusal sentence of codeSettingsOf. */
export type CodeSettingsRefusalCode =
  | 'release-not-verified'
  | 'release-bytes-differ'
  | 'not-a-release'
  | 'agent-not-in-release'
  | 'code-settings-refused'

/** The code version settings of one agent, or a refusal: a stable code and one sentence that says the fix. */
export type CodeSettingsResult =
  { ok: true; value: CodeSettings } | { ok: false; code: CodeSettingsRefusalCode; sentence: string }

const refuse = (code: CodeSettingsRefusalCode, sentence: string): CodeSettingsResult => ({
  ok: false,
  code,
  sentence,
})

type Approval = Agent['approvals'][number]

const typeOf = Object.fromEntries(settingTable.map((row) => [row.key, row.type])) as Record<
  SettingKey,
  SettingDeclaration['type']
>

const value = (key: SettingKey, raw: SettingValue['value'], target?: string): SettingValue => {
  const one: SettingValue = { key, type: typeOf[key], value: raw }
  return target === undefined ? one : { ...one, target }
}

interface StepApproval {
  roles: string[]
  count: number
  channel: string
}

function approvalValues(approvals: Approval[]): SettingValue[] {
  const steps = new Map<string, StepApproval>()
  for (const { step, who, channel, required_count: count = 1 } of approvals) {
    const seen = steps.get(step) ?? { roles: [], count, channel }
    const roles = seen.roles.includes(who) ? seen.roles : [...seen.roles, who]
    steps.set(step, { ...seen, roles, count: Math.max(seen.count, count) })
  }
  return [...steps].flatMap(([step, one]) => [
    value('approval.count', one.count, step),
    value('approval.roles', one.roles, step),
    value('approval.channel', one.channel, step),
  ])
}

const frameworkValues = (): SettingValue[] =>
  settingTable
    .filter((row) => row.starts_from === 'framework' && row.status === 'ready')
    .flatMap((row) => frameworkStart(row, undefined) ?? [])

function settingsOf(agent: Agent): SettingValue[] {
  const { per_run: run, per_month: month } = agent.budget
  return [
    ...agent.hosts.map((host) => value('host.on', true, host)),
    value('budget.run.money', { ...run }),
    ...(month ? [value('budget.month.money', { ...month })] : []),
    ...approvalValues(agent.approvals),
    ...frameworkValues(),
  ]
}

/**
 * A shape check only, not a trust boundary: anyone can build this object. The caller must pass the result the
 * release verifier, verifyEnvelope, returned for the release.
 */
const isVerified = (input: unknown): input is Extract<Verified<unknown>, { ok: true }> => {
  if (typeof input !== 'object' || input === null) return false
  const { ok, bytes, keyid } = input as Record<string, unknown>
  return ok === true && bytes instanceof Uint8Array && typeof keyid === 'string' && keyid !== ''
}

const parsed = (bytes: Uint8Array): unknown => {
  try {
    return JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(bytes))
  } catch {
    return undefined
  }
}

/**
 * The code version settings of one agent, read only from a release whose signature was verified: pass the result
 * of verifyEnvelope with the release payload type. The code version is the SHA-256 of the signed payload bytes.
 * Hosts are the declared candidates, budgets keep the release's currency, approvals give count, roles and channel
 * per step, and pause and runs per day take the framework's starting value. Pure: no I/O and no clock.
 */
export function codeSettingsOf(verified: unknown, agent: string): CodeSettingsResult {
  if (!isVerified(verified))
    return refuse(
      'release-not-verified',
      'Code settings are read only from a verified signed release; verify the release envelope with verifyEnvelope and pass its result, never an unsigned agent.json or a raw object.',
    )
  if (!isDeepStrictEqual(parsed(verified.bytes), verified.payload))
    return refuse(
      'release-bytes-differ',
      'The release payload differs from its signed bytes; pass the verifier result unchanged.',
    )
  const release = readRelease(verified.payload)
  if (!release.ok)
    return refuse(
      'not-a-release',
      'The signed payload is not a release; verify a release envelope, signed with the release payload type.',
    )
  const found = release.value.projection.agents.find((one) => one.name === agent)
  if (!found)
    return refuse(
      'agent-not-in-release',
      `The release has no agent ${agent}; name an agent of the release projection.`,
    )
  const checked = checkCodeSettings({
    schema_version: '1.0.0',
    doc_type: 'baori.code-settings',
    agent,
    code_version: digestOf(verified.bytes),
    candidates: { hosts: [...found.hosts] },
    settings: settingsOf(found),
  })
  if (checked.ok) return checked
  const reasons = checked.problems.map((problem) => problem.message).join(' ')
  return refuse(
    'code-settings-refused',
    `The release of agent ${agent} gives settings that checkCodeSettings refuses; fix the release. ${reasons}`,
  )
}
