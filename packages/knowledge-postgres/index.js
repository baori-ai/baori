import manifest from './package.json' with { type: 'json' }

/** The Postgres knowledge driver's metadata, the `baori` block of this package's package.json, read as data. */
export const driver = manifest.baori
