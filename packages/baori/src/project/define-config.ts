/** How long one memory keeps a record after its last write, in the environment the build runs for. */
export interface MemoryRetention {
  readonly keepDays: number
}

/** baori.config.ts: the project's identity and wiring. Connections live in config/connections.ts. */
export interface BaoriConfig {
  readonly namespace?: string
  /** Retention per memory by its grant name, such as customer-notes, overriding the class's keepDays. */
  readonly memory?: Readonly<Record<string, MemoryRetention>>
}

/** Declares the project config with its types checked. */
export function defineConfig(config: BaoriConfig): BaoriConfig {
  return config
}
