import type { Price } from './types.js'

/** One pinned model a driver answers: its most output tokens and its default price per million tokens. */
export interface DriverModel {
  readonly maxTokens: number
  readonly price: Readonly<Price>
}

/** A model driver's metadata: the connection it needs, its API version and its pinned models. */
export interface DriverMetadata {
  readonly driver: string
  readonly kind: 'model'
  readonly key?: string
  readonly url?: string
  readonly env: string
  readonly version: string
  readonly models: Readonly<Record<string, DriverModel>>
  readonly open?: DriverModel
  /** Where the pinned prices were read and the day they were checked. */
  readonly prices?: { readonly source: string; readonly checked: string }
}
