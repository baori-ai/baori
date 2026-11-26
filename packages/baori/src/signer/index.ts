/**
 * The laptop's signers behind the Signer seam: the test key for test scope and the presence helper adapter for strict
 * scope, picked by signerChoice.
 */
export { signerChoice, signerForScope, type SignerChoiceOptions } from './choose.js'
export { helperVariable, installedHelperPath, resolveHelper } from './helper-path.js'
export { helperReplyBytes, helperWaitMs } from './helper-run.js'
export { thisLaptop, type Laptop } from './places.js'
export { presenceSigner, type HelperPlace, type PresenceKey } from './presence.js'
export { keyIdOf, testKeyId, testKeySigner, type TestKeySigner } from './local-key.js'
export { policyStrictKey } from './strict-key.js'
