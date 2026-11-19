import { badParkThreshold } from '../../errors/config/project.js'
import type { BaoriConfig } from '../../project/define-config.js'

/** How long a wait may sleep inside one invocation before it parks, when baori.config.ts says nothing. */
export const defaultParkThreshold = 30

/** The park threshold in seconds; a value that is no positive whole number stops the build. */
export function parkThresholdOf(config: BaoriConfig | undefined): number {
  const value: unknown = config?.parkThresholdSeconds
  if (value === undefined) return defaultParkThreshold
  if (typeof value === 'number' && Number.isInteger(value) && value > 0) return value
  throw badParkThreshold(value)
}
