import { randomBytes } from 'node:crypto'

const alphabet = '0123456789ABCDEFGHJKMNPQRSTVWXYZ'

/** A new case id: C- and an uppercase ULID (48 bits of the clock, 80 random bits), by the clock the caller gives. */
export function newCaseId(now: Date): string {
  let time = now.getTime()
  let head = ''
  for (let place = 0; place < 10; place += 1) {
    head = (alphabet[time % 32] ?? '0') + head
    time = Math.floor(time / 32)
  }
  const tail = [...randomBytes(16)].map((byte) => alphabet[byte % 32] ?? '0').join('')
  return `C-${head}${tail}`
}
