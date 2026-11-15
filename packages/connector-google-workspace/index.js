import manifest from './package.json' with { type: 'json' }

/** The Google Workspace connector's metadata, the `baori` block of this package's package.json, read as data. */
export const connector = manifest.baori
