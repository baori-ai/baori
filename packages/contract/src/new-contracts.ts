import type { ValidateFunction } from 'ajv/dist/2020.js'

import { checker, type ContractName, type SchemaMode } from './pinning/fixtures.js'
import { run, type Checked } from './validate.js'
import type * as T from './types.js'

export type { Release, TrustPolicy, BaoriState, CaseFile, Receipt, SourceUpload } from './types.js'
export {
  conformanceFixtures,
  contractNames,
  verdict as fixtureVerdict,
  type ContractName,
  type Expect,
  type Fixture,
  type SchemaMode,
} from './pinning/fixtures.js'

function checked<T>(
  contract: Exclude<ContractName, 'common'>,
  mode: SchemaMode,
  value: unknown,
): Checked<T> {
  return run(checker(contract, mode) as ValidateFunction<T>, value)
}

/** Checks a release bundle (C8) the way a writer must: closed objects and closed enums. */
export function checkRelease(value: unknown): Checked<T.Release> {
  return checked<T.Release>('release', 'writer', value)
}

/** Reads a release bundle the way a consumer may: unknown fields and unknown open values are accepted. */
export function readRelease(value: unknown): Checked<T.Release> {
  return checked<T.Release>('release', 'reader', value)
}

/** Checks a trust policy (C10) as a writer. */
export function checkTrustPolicy(value: unknown): Checked<T.TrustPolicy> {
  return checked<T.TrustPolicy>('trust-policy', 'writer', value)
}

/** Reads a trust policy as a consumer. */
export function readTrustPolicy(value: unknown): Checked<T.TrustPolicy> {
  return checked<T.TrustPolicy>('trust-policy', 'reader', value)
}

/** Checks a .baori/state.json (C1b) as a writer. */
export function checkBaoriState(value: unknown): Checked<T.BaoriState> {
  return checked<T.BaoriState>('state', 'writer', value)
}

/** Reads a .baori/state.json as a consumer, the way the band does. */
export function readBaoriState(value: unknown): Checked<T.BaoriState> {
  return checked<T.BaoriState>('state', 'reader', value)
}

/** Checks a case file, already converted from YAML to JSON, as a writer. */
export function checkCaseFile(value: unknown): Checked<T.CaseFile> {
  return checked<T.CaseFile>('case', 'writer', value)
}

/** Reads a case file as a consumer. */
export function readCaseFile(value: unknown): Checked<T.CaseFile> {
  return checked<T.CaseFile>('case', 'reader', value)
}

/** Checks a session receipt as a writer. */
export function checkReceipt(value: unknown): Checked<T.Receipt> {
  return checked<T.Receipt>('receipt', 'writer', value)
}

/** Reads a session receipt as a consumer. */
export function readReceipt(value: unknown): Checked<T.Receipt> {
  return checked<T.Receipt>('receipt', 'reader', value)
}

/** Checks the parts of a source upload the runtime reads before the body (C11), as a writer. */
export function checkSourceUpload(value: unknown): Checked<T.SourceUpload> {
  return checked<T.SourceUpload>('source-upload', 'writer', value)
}

/** Reads the parts of a source upload as a consumer. */
export function readSourceUpload(value: unknown): Checked<T.SourceUpload> {
  return checked<T.SourceUpload>('source-upload', 'reader', value)
}
