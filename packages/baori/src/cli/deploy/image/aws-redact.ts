import { scrub } from '../steps.js'

/**
 * What runs when the person interrupts: the seam gets a drop function and gives back how to stop listening. The
 * real one drops the temporary files on SIGINT and SIGTERM, then ends the process.
 */
export type OnInterrupt = (drop: () => void) => () => void

/** The real interrupt seam: Ctrl-C or a terminate signal drops the temporary payload and signature, then exits. */
export const dropOnSignal: OnInterrupt = (drop) => {
  const handler = (signal: NodeJS.Signals): void => {
    drop()
    process.exit(signal === 'SIGINT' ? 130 : 143)
  }
  process.once('SIGINT', handler)
  process.once('SIGTERM', handler)
  return () => {
    process.off('SIGINT', handler)
    process.off('SIGTERM', handler)
  }
}

/** A registry auth value, however it is written, never leaves this process. */
const registryAuth =
  /(x-registry-auth|authorization|authorizationtoken|password)(["':=\s]+)(?:basic\s+|bearer\s+)?[A-Za-z0-9+/=._~-]{6,}/giu

/** Hides every secret and any registry auth value in text before it is printed or thrown. */
export function redact(text: string, secrets: readonly (string | undefined)[]): string {
  return scrub(text, secrets).replace(registryAuth, '$1$2[hidden]')
}
