/**
 * What generate-types.ts needs to make types for the seven new contracts: their schemas with the references to
 * common.json pointed at the file beside them, the source upload as a plain schema, and the signing word lists.
 */
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import type { JSONSchema } from 'json-schema-to-typescript'

const commonUrl = 'https://baori.ai/schema/common/v1.json#/'

/** The AI First contracts whose types are added after the original ones, by file and type name. */
export const addedContracts: Readonly<Record<string, string>> = {
  'release.json': 'Release',
  'trust-policy.json': 'TrustPolicy',
  'state.json': 'BaoriState',
  'case.json': 'CaseFile',
  'receipt.json': 'Receipt',
  'source-upload.json': 'SourceUpload',
  'approval-statement.json': 'ApprovalStatement',
  'policy-upload.json': 'PolicyUpload',
  'case-test.json': 'CaseTest',
  'attack-library.json': 'AttackLibrary',
  'signer-helper.json': 'SignerHelperLine',
  'project.json': 'PinnedProject',
  'people-map.json': 'PeopleMap',
  'erase-request.json': 'EraseRequest',
  'people-document.json': 'PeopleDocument',
  'desired-upload.json': 'DesiredUploadRequest',
  'trusted-root-upload.json': 'TrustedRootUploadRequest',
  'people-upload.json': 'PeopleUploadRequest',
  'rollback-request.json': 'RollbackRequest',
  'view-link.json': 'ViewLink',
  'pull-request.json': 'PullRequest',
  'run-log-read.json': 'RunLogRead',
  'run-log.json': 'RunLog',
  'environments.json': 'EnvironmentsDoc',
  'licence.json': 'Licence',
  'erase-receipt.json': 'EraseReceipt',
  'draft.json': 'DraftDescription',
  'code-settings.json': 'CodeSettings',
  'config-version.json': 'ConfigVersion',
  'enrol-request.json': 'EnrolRequest',
  'config-upload.json': 'ConfigUploadRequest',
  'location-request.json': 'LocationRequest',
  'location-upload.json': 'LocationUploadRequest',
  'slice-policy.json': 'SlicePolicy',
  'gate-request.json': 'GateRequest',
  'gate-upload.json': 'GateUploadRequest',
  'pinned-runs.json': 'PinnedRuns',
}

/** The route contracts: OpenAPI documents whose type is the UploadRequest the connector checks before the body. */
export const routeContractFiles: ReadonlySet<string> = new Set([
  'source-upload.json',
  'policy-upload.json',
  'desired-upload.json',
  'trusted-root-upload.json',
  'people-upload.json',
  'config-upload.json',
  'location-upload.json',
  'gate-upload.json',
])

/** The schemas that refer to common.json by its address. */
export const newContractFiles =
  /^(release|trust-policy|state|case|receipt|approval-statement|case-test|attack-library|signer-helper|project|people-map|erase-request|people-document|rollback-request|view-link|pull-request|run-log-read|run-log|environments|licence|erase-receipt|draft|code-settings|config-version|enrol-request|location-request|pinned-runs|gate-request)\.json$/

const read = (dir: string, file: string): unknown =>
  JSON.parse(readFileSync(join(dir, file), 'utf8'))

/** The common.json definitions written into a contract's types under their own name, so no plan type is reused. */
const commonTitles: Readonly<Record<string, { title: string }>> = {
  money: { title: 'MoneyMinor' },
  settingKey: { title: 'SettingKey' },
  settingType: { title: 'SettingType' },
  settingValue: { title: 'SettingValue' },
}

const commonDefinitions = new Map<string, unknown>()

/**
 * A common.json definition as a contract's types see it: under its own title, its own references pointed at the file,
 * and without the if and then rules that bind a value to its type, which a type cannot say.
 */
function commonDefinition(dir: string, def: string): unknown {
  const known = commonDefinitions.get(def)
  if (known !== undefined) return known
  const defs = (read(dir, 'common.json') as { $defs: Record<string, object> }).$defs
  const text = JSON.stringify(defs[def]).split('"#/$defs/').join('"common.json#/$defs/')
  const node = JSON.parse(text) as Record<string, unknown>
  delete node.allOf
  const made = withoutItemLimits(dir, { ...node, ...commonTitles[def] })
  commonDefinitions.set(def, made)
  return made
}

/** Item limits stay in the schema; a tuple type for every length up to maxItems would only bloat the types. */
function withoutItemLimits(dir: string, node: unknown): unknown {
  if (Array.isArray(node)) return node.map((item) => withoutItemLimits(dir, item))
  if (node === null || typeof node !== 'object') return node
  const ref = (node as { $ref?: unknown }).$ref
  const prefix = 'common.json#/$defs/'
  const def = typeof ref === 'string' && ref.startsWith(prefix) ? ref.slice(prefix.length) : ''
  if (Object.hasOwn(commonTitles, def)) return commonDefinition(dir, def)
  const entries = Object.entries(node).filter(([key]) => key !== 'minItems' && key !== 'maxItems')
  return Object.fromEntries(entries.map(([key, value]) => [key, withoutItemLimits(dir, value)]))
}

/**
 * A schema that refers to common.json by its address refers to the file next to it while types are made. The rules that
 * say which values go with which operation of a gate request are left out, because a type cannot say them.
 */
export function localRefs(dir: string, file: string): JSONSchema {
  const text = JSON.stringify(read(dir, file)).split(commonUrl).join('common.json#/')
  const schema = JSON.parse(text) as Record<string, unknown>
  if (file === 'gate-request.json') delete schema.allOf
  return withoutItemLimits(dir, schema) as JSONSchema
}

/** A route upload is an OpenAPI document; its checkable schemas sit under components.schemas. */
export function uploadSchemas(dir: string, file = 'source-upload.json'): JSONSchema {
  const document = localRefs(dir, file) as unknown as {
    components: { schemas: object }
  }
  const schemas = JSON.parse(
    JSON.stringify(document.components.schemas).split('#/components/schemas/').join('#/$defs/'),
  ) as Record<string, JSONSchema>
  return { ...schemas.UploadRequest, $defs: schemas }
}

/** The payload types, refusal codes and signature schemes of common.json as three constant lists. */
export function signingLists(dir: string): string {
  const defs = (read(dir, 'common.json') as { $defs: Record<string, { enum: string[] }> }).$defs
  const list = (def: string, name: string): string => {
    const items = (defs[def]?.enum ?? []).map((value) => `  '${value}',\n`).join('')
    return `/** $defs.${def} of schema/common.json, in its order. */\nexport const ${name} = [\n${items}] as const\n`
  }
  return [
    list('payloadType', 'payloadTypes'),
    list('signatureRefusal', 'refusalCodes'),
    list('signatureScheme', 'signatureSchemes'),
  ].join('\n')
}

interface EventsSchema {
  $defs: {
    custom: { properties: { name: { enum: string[] } } }
    runParked: { properties: { reason: { enum: string[] } } }
  }
}

/** The names of the CUSTOM events Baori emits and the reasons a run parks for, each as a list and a type. */
export function customEvents(dir: string): string {
  const { custom, runParked } = (read(dir, 'events.json') as EventsSchema).$defs
  const lines = (names: readonly string[]): string => names.map((name) => `  '${name}',\n`).join('')
  const items = lines(custom.properties.name.enum)
  const reasons = lines(runParked.properties.reason.enum)
  return [
    '/**',
    ' * The names of the CUSTOM events Baori emits, from the CUSTOM name enum in events.json.',
    ' */',
    `export const customEventNames = [\n${items}] as const\n`,
    'export type CustomEventName = (typeof customEventNames)[number]\n',
    '/** Why a run parks, from the reason enum of run.parked in events.json. */',
    `export const parkReasons = [\n${reasons}] as const\n`,
    'export type ParkReason = (typeof parkReasons)[number]\n',
  ].join('\n')
}

/** The B7 table of controls.json as one constant. */
export function controlTableConst(dir: string): string {
  const table = (read(dir, 'controls.json') as { $defs: { controlTable: { const: unknown } } })
    .$defs.controlTable.const
  return [
    '/** The B7 table, word for word, from the controlTable const in controls.json. */',
    `export const controlTableData: ControlTable = ${JSON.stringify(table)}\n`,
  ].join('\n')
}

/** The settings table of code-settings.json as one constant, each setting defined once. */
export function settingTableConst(dir: string): string {
  const table = (read(dir, 'code-settings.json') as { $defs: { settingTable: { const: unknown } } })
    .$defs.settingTable.const
  return [
    '/** The settings table, row for row, from the settingTable const in code-settings.json. */',
    `export const settingTableData: SettingTable = ${JSON.stringify(table)}\n`,
  ].join('\n')
}
