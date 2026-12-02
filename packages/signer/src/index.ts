/** @baori/signer: the laptop's signers and the trust policy builder (the frozen export list, FR-17). */
export type { Signer, SignerScheme } from '@baori/contract/signing'
export type { SignerScope, ProjectRef, SignerChoice } from './types.js'
export { signerChoice, signerForScope } from './choose.js'
export { helperVariable, installedHelperPath, resolveHelper } from './helper-path.js'
export { helperReplyBytes, helperWaitMs } from './helper-run.js'
export { thisLaptop, type Laptop } from './places.js'
export { presenceSigner, type PresenceKey } from './presence.js'
export { keyIdOf, testKeyId, testKeySigner } from './local-key.js'
export { policyStrictKey } from './strict-key.js'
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
} from './policy/build.js'
export { removePlanLimits, type RemoveLimitsOptions } from './policy/remove-limits.js'
export {
  addPolicyKey,
  removePolicyKey,
  type AddKeyOptions,
  type RemoveKeyOptions,
} from './policy/key-change.js'
