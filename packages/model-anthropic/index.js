import manifest from './package.json' with { type: 'json' }

/** The Anthropic driver's metadata, the `baori` block of this package's package.json, read as data. */
export const driver = manifest.baori
