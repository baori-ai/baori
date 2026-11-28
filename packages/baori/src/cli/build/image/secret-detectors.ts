/** One fixed detector: its name in the refusal and the pattern that finds a secret-shaped value. */
export interface Detector {
  readonly name: string
  readonly pattern: RegExp
}

/** The detector that also runs over binaries and model weights: a PEM private key block. */
export const pemDetector: Detector = {
  name: 'PEM private key',
  pattern: /-----BEGIN (?:[A-Z]{2,10} )*PRIVATE KEY(?: BLOCK)?-----/,
}

/** The high-confidence detectors for text files, each with a fixed shape and no tuning. */
export const textDetectors: readonly Detector[] = [
  pemDetector,
  { name: 'AWS access key id', pattern: /\b(?:AKIA|ASIA)[0-9A-Z]{16}\b/ },
  { name: 'Google API key', pattern: /\bAIza[0-9A-Za-z_-]{35}\b/ },
  {
    name: 'GitHub token',
    pattern: /\b(?:gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{50,})/,
  },
  { name: 'Slack token', pattern: /\bxox[abeprs]-[0-9A-Za-z-]{10,}/ },
  { name: 'Stripe or provider secret key', pattern: /\b[sr]k_live_[0-9A-Za-z]{16,}/ },
  { name: 'API secret key (sk-)', pattern: /\bsk-[A-Za-z0-9_-]{20,}/ },
  { name: 'JSON Web Token', pattern: /\beyJ[\w-]{8,}\.eyJ[\w-]{8,}\.[\w-]{8,}/ },
  { name: 'DigitalOcean token', pattern: /\bdo[por]_v1_[0-9a-f]{64}\b/ },
]

/** A secret-named field with a long value: the name, then : or =, then the value in group 1. */
export function namedValue(): RegExp {
  return /(?:secret|token|password|passwd|api[_-]?key|private[_-]?key|credential)[\w-]{0,12}["']?\s*[:=]\s*["']?([A-Za-z0-9+/=_.-]{20,})/gi
}

/** The name of the detector for a secret-named value that is long and random enough. */
export const highEntropyName = 'secret-named high-entropy value'

const entropyFloor = 3.5

/** Bits of Shannon entropy per character of a value. */
export function entropyOf(value: string): number {
  const counts = new Map<string, number>()
  for (const char of value) counts.set(char, (counts.get(char) ?? 0) + 1)
  let bits = 0
  for (const count of counts.values()) {
    const share = count / value.length
    bits -= share * Math.log2(share)
  }
  return bits
}

/** True when a value read after a secret name looks random: letters and digits mixed, and entropy at the floor. */
export function looksRandom(value: string): boolean {
  return /[A-Za-z]/.test(value) && /\d/.test(value) && entropyOf(value) >= entropyFloor
}
