import { badParkThreshold, badProfile } from '../../errors/config/project.js'
import type { BaoriConfig, TimeProfile } from '../../project/define-config.js'

/** How long a wait may sleep inside one invocation before it parks, when baori.config.ts says nothing. */
const defaultParkThreshold = 30

/** The park threshold of each time profile of section 11.1, in seconds. */
const profileParkThresholds: Readonly<Record<TimeProfile, number>> = { 'test-fast': 2 }

/** The time profile baori.config.ts names, or none; a name that is no profile stops the build. */
export function profileOf(config: BaoriConfig | undefined): TimeProfile | undefined {
  const value: unknown = config?.profile
  if (value === undefined) return undefined
  if (typeof value === 'string' && Object.hasOwn(profileParkThresholds, value)) {
    return value as TimeProfile
  }
  throw badProfile(value)
}

/**
 * The park threshold in seconds: the one baori.config.ts sets, else its profile's, else 30. A value
 * that is no positive whole number stops the build.
 */
export function parkThresholdOf(config: BaoriConfig | undefined): number {
  const value: unknown = config?.parkThresholdSeconds
  if (value === undefined) {
    const profile = profileOf(config)
    return profile === undefined ? defaultParkThreshold : profileParkThresholds[profile]
  }
  if (typeof value === 'number' && Number.isInteger(value) && value > 0) return value
  throw badParkThreshold(value)
}
