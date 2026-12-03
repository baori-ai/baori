import { checked, type SchemaMode } from '../pinning/fixtures.js'
import type { Problem } from '../validate.js'
import { settingTableData } from '../types.js'
import type * as T from '../types.js'

/**
 * The writer checks of code-settings.json and config-version.json: the schema, then what a schema cannot say. No
 * value names a person or holds an address, a phone number or a secret; each key is in the settings table with its
 * declared type and target, once per target; the sequence and previous digest form a chain. Each refusal is a
 * sentence that says the fix, with its stable code beside it.
 */
const sentences = {
  'settings-shape': 'The value at {0} {1}. Change it to match {2}.json.',
  'settings-key-unknown': '{0} is not in the settings table. Use a key the table declares.',
  'settings-type-mismatch': '{0} is a {1} setting, not {2}. Write type {1} with such a value.',
  'settings-value-missing': '{0} has no value. Give it a value in the shape its type names.',
  'settings-target': '{0} {1}',
  'settings-duplicate': '{0} is set twice. Keep one value for each key and target.',
  'settings-address': '{0} holds an address, a phone number or a person. {1}',
  'settings-secret': '{0} holds a secret. Remove it; secrets are set on the runtime only.',
  'config-sequence': 'sequence is {0}. Start at 1 and add one for each new config version.',
  'config-previous-at-first': 'The first config version has no previous one. Remove previous.',
  'config-previous-missing': 'sequence {0} needs previous. Add the digest of the previous version.',
  'config-previous-digest': 'Write previous as sha256:<hex> over the previous signed payload.',
  'config-made-for': 'Write made_for as sha256:<hex> of the signed release, never its label.',
  'config-computed-field': 'Remove {0}; class, fit and confirmation are computed by code.',
} as const

export type SettingsProblemCode = keyof typeof sentences
export const settingsProblemCodes = Object.keys(sentences) as SettingsProblemCode[]
export interface SettingsProblem extends Problem {
  code: SettingsProblemCode
}
export type SettingsChecked<T> = { ok: true; value: T } | { ok: false; problems: SettingsProblem[] }

type Code = SettingsProblemCode
type Raw = Record<string, unknown>
type Contract = 'code-settings' | 'config-version'
type Rules = (raw: Raw) => SettingsProblem[]
const isRaw = (value: unknown): value is Raw =>
  typeof value === 'object' && value !== null && !Array.isArray(value)
const say = (code: Code, path: string, ...args: (string | undefined)[]): SettingsProblem => ({
  code,
  path,
  message: sentences[code].replace(/\{(\d)\}/g, (_, i: string) => args[Number(i)] ?? ''),
})
const shape = (p: Problem, c: Contract) => say('settings-shape', p.path, p.path, p.message, c)
const declarations = new Map<string, T.SettingDeclaration>(settingTableData.map((r) => [r.key, r]))
const digest = /^sha256:[0-9a-f]{64}$/
const addressLike =
  /@|[a-z][a-z0-9+.-]*:\/\/|^www\.|\+\d[\d\s().-]{6,}\d|(^|\D)\d{3}[\s.-]\d{3,4}[\s.-]\d{3,4}(\D|$)/i
const tokenLike =
  /sk-[A-Za-z0-9_-]{16,}|ghp_[A-Za-z0-9]{20,}|xox[abp]-[A-Za-z0-9-]{10,}|\b(AKIA|ASIA)[0-9A-Z]{16}\b|eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.|[0-9a-fA-F]{32,}/
const encoded = (text: string): boolean =>
  (text.match(/[A-Za-z0-9+/_]{32,}/g) ?? []).some((r) => /[0-9]/.test(r) && /[A-Za-z]/.test(r))
const secretField = /secret|password|token|api_?key|credential/i
const personField = /^(email|phone|person|people|user|address)/i
const computedField = /^(class|change_class|fits?|confirmed|owner_confirmed)$/
const fix: Record<string, string> = {
  roles: 'Name a role, such as finance-lead, instead; the permission snapshot says who holds it.',
  route: 'Write role:<role> or channel:<driver> instead, such as channel:slack.',
  channel: 'Name a notification driver, such as email or slack, instead.',
  'bare-host': 'Write the bare host name, such as api.shopify.com, with no scheme, port or path.',
  person: 'Remove it; a settings document names roles and channels only, never a person.',
  agent: 'is set for the whole agent. Remove its target.',
  step: 'is set for one step. Add the step it is for as its target.',
  host: 'is set for one host. Add the candidate host it is for as its target.',
}
const isDigest = (value: unknown): boolean => typeof value === 'string' && digest.test(value)

function textProblems(text: string, path: string, type: unknown): SettingsProblem[] {
  if (addressLike.test(text))
    return [say('settings-address', path, path, fix[String(type)] ?? fix.person)]
  if (tokenLike.test(text) || encoded(text)) return [say('settings-secret', path, path)]
  return []
}

function fieldProblems(raw: Raw, at: string): SettingsProblem[] {
  return Object.keys(raw).flatMap((field) => {
    const path = `${at}/${field}`
    if (computedField.test(field)) return [say('config-computed-field', path, field)]
    if (secretField.test(field)) return [say('settings-secret', path, path)]
    if (personField.test(field)) return [say('settings-address', path, path, fix.person)]
    return []
  })
}

const isText = (t: unknown[]): t is [string, string, unknown] => typeof t[0] === 'string'
function stringsOf({ target, type, value }: Raw, at: string): [string, string, unknown][] {
  const path = (i: number) => (Array.isArray(value) ? `${at}/value/${String(i)}` : `${at}/value`)
  const values = [value].flat().map((one, i) => [one, path(i), type])
  return [[target, `${at}/target`, 'bare-host'], ...values].filter(isText)
}

function entryProblems(entry: unknown, at: string, seen: Set<string>): SettingsProblem[] {
  if (!isRaw(entry)) return []
  const { key, target, type, value } = entry
  const found = [
    ...fieldProblems(entry, at),
    ...stringsOf(entry, at).flatMap((text) => textProblems(...text)),
  ]
  if (value === undefined) found.push(say('settings-value-missing', `${at}/value`, String(key)))
  const row = declarations.get(String(key))
  if (row === undefined) return [...found, say('settings-key-unknown', `${at}/key`, String(key))]
  if (type !== row.type)
    found.push(say('settings-type-mismatch', `${at}/type`, row.key, row.type, String(type)))
  if ((row.target === 'agent') !== (target === undefined))
    found.push(say('settings-target', `${at}/target`, row.key, fix[row.target]))
  const one = typeof target === 'string' ? `${row.key} for ${target}` : row.key
  if (seen.has(one)) found.push(say('settings-duplicate', at, one))
  seen.add(one)
  return found
}

const valuesProblems = (list: unknown, at: string, seen = new Set<string>()): SettingsProblem[] =>
  (Array.isArray(list) ? list : []).flatMap((e, i) => entryProblems(e, `${at}/${String(i)}`, seen))

function sequenceProblems({ sequence, previous }: Raw): SettingsProblem[] {
  if (typeof sequence !== 'number' || !Number.isInteger(sequence) || sequence < 1)
    return [say('config-sequence', '/sequence', String(sequence))]
  if (sequence === 1 && previous !== undefined)
    return [say('config-previous-at-first', '/previous')]
  if (sequence > 1 && previous === undefined)
    return [say('config-previous-missing', '/previous', String(sequence))]
  return []
}

const previousProblems = ({ previous }: Raw): SettingsProblem[] =>
  previous === undefined || isDigest(previous) ? [] : [say('config-previous-digest', '/previous')]

const madeForProblems = ({ made_for: madeFor }: Raw): SettingsProblem[] =>
  isDigest(madeFor) ? [] : [say('config-made-for', '/made_for')]

function withCodes<V>(contract: Contract, mode: SchemaMode, value: unknown): SettingsChecked<V> {
  const result = checked<V>(contract, mode, value)
  if (result.ok) return result
  return { ok: false, problems: result.problems.map((p) => shape(p, contract)) }
}

function writerCheck<V>(contract: Contract, value: unknown, rules: Rules): SettingsChecked<V> {
  const found = isRaw(value) ? rules(value) : []
  return found.length > 0 ? { ok: false, problems: found } : withCodes<V>(contract, 'writer', value)
}

const hostsOf = (raw: Raw): unknown[] =>
  isRaw(raw.candidates) && Array.isArray(raw.candidates.hosts) ? raw.candidates.hosts : []

/** Checks a code version settings document as a writer: the schema, then the settings rules beside it. */
export function checkCodeSettings(value: unknown): SettingsChecked<T.CodeSettings> {
  return writerCheck<T.CodeSettings>('code-settings', value, (raw) => [
    ...fieldProblems(raw, ''),
    ...hostsOf(raw).flatMap((host, i) =>
      textProblems(String(host), `/candidates/hosts/${String(i)}`, 'bare-host'),
    ),
    ...valuesProblems(raw.settings, '/settings'),
  ])
}

/** Reads a code version settings document as a consumer: unknown fields and setting keys are accepted. */
export function readCodeSettings(value: unknown): SettingsChecked<T.CodeSettings> {
  return withCodes<T.CodeSettings>('code-settings', 'reader', value)
}

/** Checks a config version as a writer: the schema, then the people, secret, table and chain rules beside it. */
export function checkConfigVersion(value: unknown): SettingsChecked<T.ConfigVersion> {
  return writerCheck<T.ConfigVersion>('config-version', value, (raw) => [
    ...fieldProblems(raw, ''),
    ...madeForProblems(raw),
    ...sequenceProblems(raw),
    ...previousProblems(raw),
    ...valuesProblems(raw.values, '/values'),
  ])
}

/** Reads a config version as a consumer: unknown fields and setting keys are accepted, as an older reader must. */
export function readConfigVersion(value: unknown): SettingsChecked<T.ConfigVersion> {
  return withCodes<T.ConfigVersion>('config-version', 'reader', value)
}
