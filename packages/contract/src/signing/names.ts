/**
 * The runtime names of the signing seam. The payload types, refusal codes and schemes are the enums of
 * schema/common.json; test/common.test.ts fails when a list here differs from common.json by one value or by order.
 * types.ts holds only types.
 */
export { payloadTypes, refusalCodes, signatureSchemes } from '../types.js'

/** The Fulcio certificate extension naming the source repository by its stable id. */
export const fulcioSourceRepositoryIdentifier = '1.3.6.1.4.1.57264.1.15'

/** The Fulcio certificate extension naming the source repository owner by its stable id. */
export const fulcioSourceRepositoryOwnerIdentifier = '1.3.6.1.4.1.57264.1.17'
