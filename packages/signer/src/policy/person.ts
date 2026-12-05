import { randomBytes as systemRandomBytes } from 'node:crypto'

import type { RandomBytes } from './types.ts'

const crockford = '0123456789ABCDEFGHJKMNPQRSTVWXYZ'

const encode = (value: bigint, places: number): string => {
  let rest = value
  let text = ''
  for (let place = 0; place < places; place += 1) {
    text = (crockford[Number(rest % 32n)] ?? '0') + text
    rest /= 32n
  }
  return text
}

/** A ULID (48-bit time, 80 random bits), made with node:crypto unless told otherwise. */
export function newPersonId(
  randomBytes: RandomBytes = systemRandomBytes,
  now: () => Date = () => new Date(),
): string {
  let bits = 0n
  for (const byte of randomBytes(10)) bits = (bits << 8n) | BigInt(byte)
  return encode(BigInt(now().getTime()), 10) + encode(bits, 16)
}
