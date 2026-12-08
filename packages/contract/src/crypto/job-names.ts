/** The security jobs of the suite, as crypto-suite.json names them (FR-50). types.ts holds only types. */
export const jobs = [
  'transit',
  'signing.longLived',
  'signing.request',
  'sealing',
  'mac',
  'keyedDigest',
  'kdf',
  'digest',
] as const
