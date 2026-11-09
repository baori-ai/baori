/** baori.config.ts: the project's identity and wiring. Connections live in config/connections.ts. */
export interface BaoriConfig {
  readonly namespace?: string
}

/** Declares the project config with its types checked. */
export function defineConfig(config: BaoriConfig): BaoriConfig {
  return config
}
