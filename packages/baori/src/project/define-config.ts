import type { CryptoSetting } from '@baori/contract/crypto'

/** How long one memory keeps a record after its last write, in the environment the build runs for. */
interface MemoryRetention {
  readonly keepDays: number
}

/** baori.config.ts: the project's identity and wiring. Connections live in config/connections.ts. */
export interface BaoriConfig {
  readonly namespace?: string
  /** The module packages whose agents the project loads read only, such as @acme/scout. */
  readonly modules?: readonly string[]
  /** Retention per memory by its grant name, such as customer-notes, overriding the class's keepDays. */
  readonly memory?: Readonly<Record<string, MemoryRetention>>
  /** What baori dev --live reaches. Off by default: connector tools stay on fakes. */
  readonly dev?: DevSettings
  /** How long each kind of parked step waits, as a duration such as 30m, 24h or 7d. Each key left out keeps its default. */
  readonly deadlines?: DeadlineSettings
  /** How many seconds a wait may last inside one invocation before the run parks and a wake resumes it. Default 30. */
  readonly parkThresholdSeconds?: number
  /**
   * A time profile for tests. test-fast: a ceiling of 60 s, slices of 45 s, a checkpoint every 5 s
   * and a park threshold of 2 s. Absent for normal time.
   */
  readonly profile?: TimeProfile
  /**
   * How many days a run's working files are kept after the run is resolved. Default 14. INDEX.md
   * and NOTES.md follow the run record.
   */
  readonly runFolderDays?: number
  /** How baori build --image is configured. */
  readonly build?: BuildSettings
  /**
   * Named https addresses a caller may ask a run's result to be sent to. Each holds the url and the
   * NAME of the environment variable that holds its signing secret, never the secret itself.
   */
  readonly deliveries?: Readonly<Record<string, DeliveryAddress>>
  /**
   * How an agent tells people it is an AI, in the project's own words: one sentence per language, such as
   * { en: '...', nl: '...' }. Each one is said, in this order. Left out, baori says its own sentence.
   */
  readonly disclosure?: Readonly<Record<string, string>>
  /**
   * A stricter cryptography setting: a higher floor, two locks on request signatures, shorter key change
   * periods. It can only be stricter than the one baori ships; a weaker value stops the build.
   */
  readonly crypto?: CryptoSetting
}

/** One delivery address: where the result goes and the name of the secret that signs it. */
interface DeliveryAddress {
  readonly url: string
  readonly secret: string
  /** During a rotation: the name of the secret being retired. Give it with previousUntil. */
  readonly previousSecret?: string
  /** During a rotation: when the previous secret stops signing, an ISO date-time at most 30 days ahead. */
  readonly previousUntil?: string
}

/** The settings of baori build --image. */
interface BuildSettings {
  /** The image size ceiling in MB baori build --image warns past. The default is used when left out. */
  readonly maxImageMb?: number
}

/** The time profiles of section 11.1. */
export type TimeProfile = 'test-fast'

/** The deadline of each kind of wait. Model and webhook kinds are checked only until the guard acts on them. */
interface DeadlineSettings {
  /** A model call that answers by callback. Default 30m. */
  readonly modelCallback?: string
  /** A model batch job. Default 24h. */
  readonly modelBatch?: string
  /** A slow tool's ticket, when its line has no within. Default 1h. */
  readonly slowTool?: string
  /** A webhook the agent waits on. Default 24h. */
  readonly webhook?: string
  /** An approval whose line and agent.yaml entry declare no within, remindAfter or escalateAfter. */
  readonly approval?: ApprovalDeadlineSettings
}

/** The default timing of an approval that declares none: 7d, reminders at 1d and 3d, escalation at 5d. */
interface ApprovalDeadlineSettings {
  readonly within?: string
  readonly remindAfter?: string
  readonly remindAgainAfter?: string
  readonly escalateAfter?: string
}

/** The settings of baori dev. */
interface DevSettings {
  /** True makes dev --live call each granted tool the guard expresses for real, through its fence and approvals. */
  readonly liveTools?: boolean
}

/** Declares the project config with its types checked. */
export function defineConfig(config: BaoriConfig): BaoriConfig {
  return config
}
