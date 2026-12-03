import type { CodeSettings, ConfigVersion, SettingDeclaration, SettingValue } from '../types.js'
import { classifyChange } from './classify.js'
import { declarationOf, frameworkStart, valueProblem } from './declarations.js'
import type { SettingRefusal, SettingRefusalCode } from './declarations.js'

/** The stable code beside each refusal sentence of fitOf. */
export type FitRefusalCode =
  | SettingRefusalCode
  | 'other-agent'
  | 'not-declared-yet'
  | 'not-declared-by-code'
  | 'host-not-candidate'
  | 'unknown-step'

/** Why a config version does not fit: a stable code, one sentence naming the setting and the fix, and where. */
export interface FitRefusal {
  code: FitRefusalCode
  sentence: string
  key?: string
  target?: string
}

/**
 * Fits, with every value in full (the config version's values over the code version's starting values), or does
 * not fit, with every refusal.
 */
export type Fit = { ok: true; values: SettingValue[] } | { ok: false; refusals: FitRefusal[] }

const idOf = (value: Pick<SettingValue, 'key' | 'target'>): string =>
  `${value.key}\n${value.target ?? ''}`

const at = (refusal: SettingRefusal | FitRefusal, value: SettingValue): FitRefusal =>
  value.target === undefined
    ? { ...refusal, key: value.key }
    : { ...refusal, key: value.key, target: value.target }

interface Code {
  starts: Map<string, SettingValue>
  hosts: Set<string>
  steps: Set<string>
}

const codeOf = (code: CodeSettings): Code => {
  const steps = code.settings.flatMap((one) =>
    one.target !== undefined && declarationOf(one.key)?.target === 'step' ? [one.target] : [],
  )
  return {
    starts: new Map(code.settings.map((one) => [idOf(one), one])),
    hosts: new Set(code.candidates.hosts),
    steps: new Set(steps),
  }
}

function placeProblem(
  declaration: SettingDeclaration,
  value: SettingValue,
  code: Code,
): FitRefusal | undefined {
  const { name, target } = declaration
  const where = String(value.target)
  if (target === 'host' && !code.hosts.has(where))
    return {
      code: 'host-not-candidate',
      sentence: `${name} ${where} is not a candidate host of this code version; switch only a declared candidate host, written exactly, or ship a code version that declares it.`,
    }
  if (target === 'step' && !code.steps.has(where))
    return {
      code: 'unknown-step',
      sentence: `${name} is set for step ${where}, which this code version does not have; name a step of the code version.`,
    }
  return undefined
}

const startOf = (declaration: SettingDeclaration, value: SettingValue, code: Code) =>
  code.starts.get(idOf(value)) ?? frameworkStart(declaration, value.target)

function valueRefusal(value: SettingValue, code: Code): FitRefusal | SettingRefusal | undefined {
  const declaration = declarationOf(value.key)
  if (!declaration)
    return {
      code: 'undeclared-setting',
      sentence: `${value.key} is not a declared setting; set only a setting of the settings table.`,
    }
  const name = declaration.name
  if (declaration.status === 'waiting')
    return {
      code: 'not-declared-yet',
      sentence: `${name} is not yet declared by any code version; it arrives when a code version declares it, so remove it from this config version.`,
    }
  const problem = valueProblem(declaration, value) ?? placeProblem(declaration, value, code)
  if (problem) return problem
  const start = startOf(declaration, value, code)
  if (!start)
    return {
      code: 'not-declared-by-code',
      sentence: `${name} is not declared by this code version; remove it, or ship a code version that declares it.`,
    }
  const classed = classifyChange(declaration, start, value)
  return classed.ok ? undefined : { code: classed.code, sentence: classed.sentence }
}

/**
 * Whether a config version fits a code version: each value declared by the table and by this code version, of the
 * declared type, inside its bounds, for a step or exact candidate host the code version has, and money in the code
 * version's currency. made_for records where a config version came from and is not checked, so a config version
 * made for another code version, or a rollback to older values, runs the same check. Pure: no I/O and no clock.
 */
export function fitOf(code: CodeSettings, config: ConfigVersion): Fit {
  const refusals: FitRefusal[] = []
  if (config.agent !== code.agent)
    refusals.push({
      code: 'other-agent',
      sentence: `This config version is for agent ${config.agent}, not ${code.agent}; make the config version for ${code.agent}.`,
    })
  const known = codeOf(code)
  const seen = new Set<string>()
  for (const value of config.values) {
    const id = idOf(value)
    const refusal = seen.has(id)
      ? {
          code: 'duplicate-setting' as const,
          sentence: `${value.key} is set twice for one target; set it once.`,
        }
      : valueRefusal(value, known)
    seen.add(id)
    if (refusal) refusals.push(at(refusal, value))
  }
  if (refusals.length > 0) return { ok: false, refusals }
  const values = new Map(known.starts)
  for (const value of config.values) values.set(idOf(value), value)
  return { ok: true, values: [...values.values()] }
}
