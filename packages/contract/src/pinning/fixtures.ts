import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import type { ValidateFunction } from 'ajv/dist/2020.js'

import { newAjv, run, type Checked } from '../validate.js'
import { policyRuleProblems } from './policy-rules.js'

/**
 * The conformance fixtures of the AI First contracts: conformance/<contract>/<pass|fail>/<name>.json with
 * <name>.expect.json beside it. An expect file holds the verdict of the strict writer schema and of the tolerant
 * reader schema, so every language runner gives the same two answers for the same bytes.
 *
 * A fixture is the document itself, except for two contracts that are not one document: a common fixture is
 * { "def": "<name in $defs>", "value": ... } and a source-upload fixture is the request the runtime checks before
 * it reads the body (the UploadRequest schema of the OpenAPI document); a policy-upload fixture is the same for its
 * route. Pass means both verdicts are true; fail means the writer refuses it, and the reader verdict says whether a
 * reader still accepts it.
 */
export const contractNames = [
  'common',
  'release',
  'trust-policy',
  'state',
  'case',
  'receipt',
  'source-upload',
  'approval-statement',
  'policy-upload',
  'case-test',
  'attack-library',
  'signer-helper',
  'project',
  'people-map',
  'erase-request',
  'people-document',
  'desired-upload',
  'trusted-root-upload',
  'people-upload',
  'rollback-request',
  'view-link',
  'pull-request',
  'run-log-read',
  'run-log',
  'environments',
  'licence',
  'erase-receipt',
  'draft',
  'code-settings',
  'config-version',
  'enrol-request',
  'config-upload',
  'location-request',
  'location-upload',
  'slice-policy',
] as const

/**
 * The contracts that are OpenAPI documents, every one named <route>-upload: a fixture is the UploadRequest the runtime
 * checks before the body.
 */
const routeContracts: ReadonlySet<string> = new Set(
  contractNames.filter((name) => name.endsWith('-upload')),
)

/** One of the contracts with conformance fixtures. */
export type ContractName = (typeof contractNames)[number]

/** Which of the two schemas of a contract gives the verdict. */
export type SchemaMode = 'writer' | 'reader'

/** The two verdicts of an expect file, and the rule that refuses a fail fixture. */
export interface Expect {
  writer: boolean
  reader: boolean
  rule: string | null
  code: string | null
}

/** One fixture with its file, its document and its expected verdicts. */
export interface Fixture {
  contract: ContractName
  kind: 'pass' | 'fail'
  name: string
  value: unknown
  expect: Expect
}

type Node = Record<string, unknown>

const root = fileURLToPath(new URL('../../', import.meta.url))
const read = (path: string): Node => JSON.parse(readFileSync(join(root, path), 'utf8')) as Node

const dirOf: Record<SchemaMode, string> = { writer: 'schema', reader: 'reader' }

const commonId = (mode: SchemaMode): string =>
  `https://baori.ai/schema/${mode === 'writer' ? '' : 'reader/'}common/v1.json`

/** The OpenAPI document holds its checkable schemas under components; the checker reads UploadRequest as a schema. */
function uploadRequest(document: Node): Node {
  const components = document.components as { schemas: Node }
  const text = JSON.stringify(components.schemas).split('#/components/schemas/').join('#/$defs/')
  return {
    $schema: document.jsonSchemaDialect,
    $id: document.$id,
    $ref: '#/$defs/UploadRequest',
    $defs: JSON.parse(text) as Node,
  }
}

const compiled = new Map<string, ValidateFunction>()

/** Compiles the schema of one contract in one mode. Common is checked by naming one of its definitions. */
function checker(contract: Exclude<ContractName, 'common'>, mode: SchemaMode): ValidateFunction {
  const key = `${contract}/${mode}`
  const known = compiled.get(key)
  if (known !== undefined) return known
  const ajv = newAjv()
  ajv.addSchema(read(`${dirOf[mode]}/common.json`))
  const document = read(`${dirOf[mode]}/${contract}.json`)
  const check = ajv.compile(routeContracts.has(contract) ? uploadRequest(document) : document)
  compiled.set(key, check)
  return check
}

/** Checks a value against one definition in the $defs of a contract, such as the reply of signer-helper. */
export function defChecker(
  contract: Exclude<ContractName, 'common'>,
  def: string,
  mode: SchemaMode,
): ValidateFunction {
  const key = `${contract}/${mode}#${def}`
  const known = compiled.get(key)
  if (known !== undefined) return known
  const ajv = newAjv()
  ajv.addSchema(read(`${dirOf[mode]}/common.json`))
  const document = read(`${dirOf[mode]}/${contract}.json`)
  ajv.addSchema(routeContracts.has(contract) ? uploadRequest(document) : document)
  const check = ajv.compile({ $ref: `${String(document.$id)}#/$defs/${def}` })
  compiled.set(key, check)
  return check
}

/** Checks a value against one definition of common.json, in writer or reader mode. */
export function commonChecker(def: string, mode: SchemaMode): ValidateFunction {
  const key = `common/${mode}/${def}`
  const known = compiled.get(key)
  if (known !== undefined) return known
  const ajv = newAjv()
  ajv.addSchema(read(`${dirOf[mode]}/common.json`))
  const check = ajv.getSchema(`${commonId(mode)}#/$defs/${def}`)
  if (check === undefined) throw new Error(`common.json has no definition named ${def}.`)
  compiled.set(key, check)
  return check
}

/** Checks a value against one contract in one mode and gives the value or the problems found. */
export function checked<T>(
  contract: Exclude<ContractName, 'common'>,
  mode: SchemaMode,
  value: unknown,
): Checked<T> {
  return run(checker(contract, mode) as ValidateFunction<T>, value)
}

/**
 * Gives the verdict of one mode for a fixture's document. A trust policy's writer verdict also holds the C10 rules
 * beside the schema (policy-rules.ts); a reader reads by the schema alone.
 */
export function verdict(contract: ContractName, value: unknown, mode: SchemaMode): boolean {
  if (contract === 'common') {
    const { def, value: inner } = value as { def: string; value: unknown }
    return commonChecker(def, mode)(inner)
  }
  const schema = checker(contract, mode)(value)
  const rules = contract === 'trust-policy' && mode === 'writer'
  return schema && (!rules || policyRuleProblems(value).length === 0)
}

/** Reads every fixture of the contracts under conformance/, in a fixed order. */
export function conformanceFixtures(): Fixture[] {
  const found: Fixture[] = []
  for (const contract of contractNames) {
    for (const kind of ['pass', 'fail'] as const) {
      const dir = join(root, 'conformance', contract, kind)
      const names = readdirSync(dir)
        .filter((file) => file.endsWith('.json') && !file.endsWith('.expect.json'))
        .sort()
      for (const file of names) {
        const name = file.slice(0, -'.json'.length)
        const at = `conformance/${contract}/${kind}/${name}`
        const expect = read(`${at}.expect.json`) as unknown as Expect
        found.push({ contract, kind, name, value: read(`${at}.json`), expect })
      }
    }
  }
  return found
}
