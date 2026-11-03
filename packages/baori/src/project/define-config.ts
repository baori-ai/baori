/** A system the project's tools talk to, with the tools that use it and the hosts it reaches. */
export interface Connection {
  readonly tools: readonly string[]
  readonly hosts: readonly string[]
}

/** baori.config.ts: the project namespace and its connections. */
export interface BaoriConfig {
  readonly namespace?: string
  readonly connections?: Readonly<Record<string, Connection>>
}

/** Declares the project config with its types checked. */
export function defineConfig(config: BaoriConfig): BaoriConfig {
  return config
}
