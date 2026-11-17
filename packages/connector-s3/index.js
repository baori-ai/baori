import manifest from './package.json' with { type: 'json' }

/** The S3 connector's metadata, the `baori` block of this package's package.json, read as data. */
export const connector = manifest.baori
