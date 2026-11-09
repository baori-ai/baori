/** One pinned model the driver answers: its most output tokens and its default price per million tokens. */
export interface DriverModel {
  readonly maxTokens: number
  readonly price: { readonly in: number; readonly out: number; readonly currency: string }
}

/** A model driver's metadata: the connection it needs, its one host, its API version and its pinned models. */
export interface DriverMetadata {
  readonly driver: string
  readonly kind: 'model'
  readonly key: string
  readonly env: string
  readonly host: string
  readonly version: string
  readonly models: Readonly<Record<string, DriverModel>>
}

/** The Anthropic driver's metadata, the `baori` block of this package's package.json, read as data. */
export declare const driver: DriverMetadata
