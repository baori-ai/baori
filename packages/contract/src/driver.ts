import type { Price } from './types.js'

/** One pinned model a driver answers: its most output tokens and its default price per million tokens. */
export interface DriverModel {
  readonly maxTokens: number
  readonly price: Readonly<Price>
}

/** One pinned embedding model: the size of its vectors and its input price per million tokens. */
export interface EmbeddingModel {
  readonly dimensions: number
  readonly price: Readonly<{ in: number; currency: Price['currency'] }>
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
  /** What any model id the owner lists gets; with no price, the owner states one per model. */
  readonly open?: { readonly maxTokens: number; readonly price?: Readonly<Price> }
  /** True for a driver that calls a hosted service at the url setting, whose host joins the connection's hosts. */
  readonly hosted?: boolean
  /** The embedding models the driver answers, by pinned id. Absent means it embeds nothing. */
  readonly embeddings?: Readonly<Record<string, EmbeddingModel>>
  /** Where the pinned prices were read and the day they were checked. */
  readonly prices?: { readonly source: string; readonly checked: string }
}

/** What a storage driver can search by: words always, meaning when it says so. */
export interface StorageAbilities {
  readonly words: true
  readonly meaning: boolean
}

/** A memory or knowledge driver's metadata. The guard does every read and write; the package is data. */
export interface StorageDriverMetadata {
  readonly driver: string
  readonly kind: 'memory' | 'knowledge'
  readonly wire: number
  readonly durable: boolean
  readonly abilities: StorageAbilities
}
