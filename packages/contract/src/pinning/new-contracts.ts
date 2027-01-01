import type { ValidateFunction } from 'ajv/dist/2020.js'

import { checked, defChecker, type SchemaMode } from './fixtures.js'
import { policyRuleProblems } from './policy-rules.js'
import { protocolChecker, type ProtocolName } from './protocol.js'
import { run, type Checked } from '../validate.js'
import type * as T from '../types.js'

export type {
  Release,
  TrustPolicy,
  BaoriState,
  CaseFile,
  Receipt,
  SourceUpload,
  ApprovalStatement,
  PolicyUpload,
  CaseTest,
  AttackLibrary,
  AttackLibraryFixture,
  SignerHelperKeyStore,
  SignerHelperRequest,
  SignerHelperReply,
  SignerHelperSignature,
  SignerHelperPublicKey,
  SignerHelperRefused,
  PinnedProject,
  PeopleMap,
  EraseRequest,
} from '../types.js'
export * from './road-contracts.js'
export * from './gate-contracts.js'
export * from './contract-names.js'
export * from './phase-i-contracts.js'
export {
  policyRuleCodes,
  policyRuleProblems,
  type PolicyRuleCode,
  type PolicyRuleProblem,
} from './policy-rules.js'
export {
  conformanceFixtures,
  defChecker,
  verdict as fixtureVerdict,
  type Expect,
  type Fixture,
  type SchemaMode,
} from './fixtures.js'
export type { ProtocolName } from './protocol.js'

/** Checks a release bundle (C8) the way a writer must: closed objects and closed enums. */
export function checkRelease(value: unknown): Checked<T.Release> {
  return checked<T.Release>('release', 'writer', value)
}

/** Reads a release bundle the way a consumer may: unknown fields and unknown open values are accepted. */
export function readRelease(value: unknown): Checked<T.Release> {
  return checked<T.Release>('release', 'reader', value)
}

/**
 * Checks a trust policy (C10) as a writer: the schema, then the rules beside it (each calls pair once and between
 * environments of the policy, no environment over the plan's runs a day).
 */
export function checkTrustPolicy(value: unknown): Checked<T.TrustPolicy> {
  const result = checked<T.TrustPolicy>('trust-policy', 'writer', value)
  if (!result.ok) return result
  const problems = policyRuleProblems(result.value)
  return problems.length === 0
    ? result
    : { ok: false, problems: problems.map(({ path, message }) => ({ path, message })) }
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

/** Checks a production approval statement (C10 rule 14) as a writer. */
export function checkApprovalStatement(value: unknown): Checked<T.ApprovalStatement> {
  return checked<T.ApprovalStatement>('approval-statement', 'writer', value)
}

/** Reads a production approval statement as a consumer. */
export function readApprovalStatement(value: unknown): Checked<T.ApprovalStatement> {
  return checked<T.ApprovalStatement>('approval-statement', 'reader', value)
}

/** Checks the parts of a policy upload the connector reads before the body, as a writer. */
export function checkPolicyUpload(value: unknown): Checked<T.PolicyUpload> {
  return checked<T.PolicyUpload>('policy-upload', 'writer', value)
}

/** Reads the parts of a policy upload as a consumer. */
export function readPolicyUpload(value: unknown): Checked<T.PolicyUpload> {
  return checked<T.PolicyUpload>('policy-upload', 'reader', value)
}

/** Checks a frozen case test (tests/cases/<case-id>.case-test.json) as a writer. */
export function checkCaseTest(value: unknown): Checked<T.CaseTest> {
  return checked<T.CaseTest>('case-test', 'writer', value)
}

/** Reads a frozen case test as a consumer. */
export function readCaseTest(value: unknown): Checked<T.CaseTest> {
  return checked<T.CaseTest>('case-test', 'reader', value)
}

/** Checks an attack library manifest, such as baori-attacks, as a writer. */
export function checkAttackLibrary(value: unknown): Checked<T.AttackLibrary> {
  return checked<T.AttackLibrary>('attack-library', 'writer', value)
}

/** Reads an attack library manifest as a consumer. */
export function readAttackLibrary(value: unknown): Checked<T.AttackLibrary> {
  return checked<T.AttackLibrary>('attack-library', 'reader', value)
}

function lineChecked<T>(def: string, mode: SchemaMode, value: unknown): Checked<T> {
  return run(defChecker('signer-helper', def, mode) as ValidateFunction<T>, value)
}

/** Checks one request line baori writes to the presence helper, strictly. */
export function checkSignerRequest(value: unknown): Checked<T.SignerHelperRequest> {
  return lineChecked<T.SignerHelperRequest>('request', 'writer', value)
}

/** Checks one reply line of the presence helper strictly: an extra field, or anything that is not a reply, fails. */
export function checkSignerReply(value: unknown): Checked<T.SignerHelperReply> {
  return lineChecked<T.SignerHelperReply>('reply', 'writer', value)
}

/** Reads one reply line of the presence helper as a tolerant consumer. */
export function readSignerReply(value: unknown): Checked<T.SignerHelperReply> {
  return lineChecked<T.SignerHelperReply>('reply', 'reader', value)
}

/** Checks a pinned project (.baori/pinned/project.json) as a writer. */
export function checkProject(value: unknown): Checked<T.PinnedProject> {
  return checked<T.PinnedProject>('project', 'writer', value)
}

/** Reads a pinned project as a consumer. */
export function readProject(value: unknown): Checked<T.PinnedProject> {
  return checked<T.PinnedProject>('project', 'reader', value)
}

/** Checks a people map (.baori/people.json) as a writer. */
export function checkPeopleMap(value: unknown): Checked<T.PeopleMap> {
  return checked<T.PeopleMap>('people-map', 'writer', value)
}

/** Reads a people map as a consumer. */
export function readPeopleMap(value: unknown): Checked<T.PeopleMap> {
  return checked<T.PeopleMap>('people-map', 'reader', value)
}

/** Checks an erase request (the I21 seam) as a writer. */
export function checkEraseRequest(value: unknown): Checked<T.EraseRequest> {
  return checked<T.EraseRequest>('erase-request', 'writer', value)
}

/** Reads an erase request as a consumer. */
export function readEraseRequest(value: unknown): Checked<T.EraseRequest> {
  return checked<T.EraseRequest>('erase-request', 'reader', value)
}

/**
 * Reads a connector protocol document (desired state, sync reply, observed state and the rest) the way a consumer
 * must: with the generated reader schema, so a document from a newer minor version still reads. A connector or Egret
 * reads with this, never with the strict writer schema.
 */
export function readProtocol(name: ProtocolName, value: unknown): Checked<unknown> {
  return run(protocolChecker(name, 'reader'), value)
}
