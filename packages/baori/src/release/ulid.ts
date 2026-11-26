/**
 * ULIDs for the ids baori release writes: 48 bits of milliseconds and 80 bits that the caller gives, in Crockford
 * base32, uppercase. The caller owns the clock and the bytes, so an id is reproducible from its inputs.
 */
const ALPHABET = '0123456789ABCDEFGHJKMNPQRSTVWXYZ'

const TIME_CHARS = 10
const RANDOM_BYTES = 10

const timeOf = (ms: number): string => {
  let rest = Math.max(0, Math.floor(ms))
  let text = ''
  for (let at = 0; at < TIME_CHARS; at += 1) {
    text = `${ALPHABET[rest % 32] ?? '0'}${text}`
    rest = Math.floor(rest / 32)
  }
  return text
}

const randomOf = (bytes: Uint8Array): string => {
  let value = 0n
  for (const byte of bytes.subarray(0, RANDOM_BYTES)) value = (value << 8n) | BigInt(byte)
  return Array.from({ length: 16 }, (_unused, at) => {
    const shift = BigInt((15 - at) * 5)
    return ALPHABET[Number((value >> shift) & 31n)] ?? '0'
  }).join('')
}

/** A ULID from a time in milliseconds and at least ten bytes. */
export function ulidOf(ms: number, bytes: Uint8Array): string {
  if (bytes.length < RANDOM_BYTES) throw new RangeError('a ULID needs ten bytes after its time')
  return `${timeOf(ms)}${randomOf(bytes)}`
}
