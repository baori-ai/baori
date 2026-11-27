import { hostname, uptime } from 'node:os'

/** This boot's id: the host and the second the machine started. The state writer (I13) uses the same value. */
export const bootId = (): string =>
  `${hostname()}-${String(Math.floor(Date.now() / 1000 - uptime()))}`
