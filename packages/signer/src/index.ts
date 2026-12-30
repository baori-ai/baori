/** @baori/signer: the laptop's signers and the trust policy builder (the frozen export list, FR-17). */
export type { Signer, SignerScheme } from '@baori/contract/signing'
export type { SignerScope, ProjectRef, SignerChoice } from './types.ts'
export { signerChoice, signerForScope } from './choose.ts'
export { helperVariable, installedHelperPath, resolveHelper } from './helper-path.ts'
export { helperReplyBytes, helperWaitMs } from './helper-run.ts'
export { thisLaptop, type Laptop } from './places.ts'
export { presenceSigner, type PresenceKey } from './presence.ts'
export { installedKey, presenceStore, type HeldKey, type PresenceStore } from './enrol.ts'
export { keyIdOf, testKeyId, testKeySigner } from './local-key.ts'
export { testKeyLocks, type TestKeyLocks } from './test-key-locks.ts'
export { policyStrictKey } from './strict-key.ts'
export {
  buildPolicy,
  newPersonId,
  type PolicyInput,
  type EnvironmentInput,
  type KeyInput,
  type PolicyLimits,
  type PolicyCall,
  type BuiltPolicy,
  type BuiltPeopleDocument,
} from './policy/build.ts'
export { removePlanLimits, type RemoveLimitsOptions } from './policy/remove-limits.ts'
export {
  addPolicyKey,
  removePolicyKey,
  type AddKeyOptions,
  type RemoveKeyOptions,
} from './policy/key-change.ts'
export {
  addPolicyEnvironment,
  type AddEnvironmentOptions,
  type AddedEnvironment,
} from './policy/add-environment.ts'
