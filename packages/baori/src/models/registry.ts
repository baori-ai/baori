import type { Driver } from '../connections/drivers.js'
import { dependencyNames, installed } from '../connectors/package/package-reader.js'
import type { ModelPrice } from './define-models.js'

/** A model the driver package declares: its most output tokens and default price. */
interface DeclaredModel {
  readonly maxTokens: number
  readonly price: ModelPrice
}

/** A model driver as its package's baori block declares it. Nothing in the package is run. */
export interface ModelDriver {
  readonly driver: string
  /** The setting that holds the key, when the driver takes one. */
  readonly key?: string
  /** The setting that holds the address, for a driver that calls a model on this machine. */
  readonly url?: string
  readonly env: string
  readonly version: string
  /** Where a person gets a test key, or for a model on this machine how to start its server. */
  readonly test_key_help?: string
  readonly models: Readonly<Record<string, DeclaredModel>>
  /** For a driver whose model ids the owner lists in config: what any of them gets, a price only when it has one. */
  readonly open?: OpenModel
  /** True for a driver that calls a hosted service at its url, whose host joins the connection's hosts. */
  readonly hosted?: boolean
  /** The embedding models the driver answers, by pinned id. */
  readonly embeddings?: Readonly<Record<string, DeclaredEmbedding>>
}

/** What any model id of an open driver gets: its most output tokens and, when the driver has one, its price. */
export interface OpenModel {
  readonly maxTokens: number
  readonly price?: ModelPrice
}

/** An embedding model the driver package declares: the size of its vectors and its input price. */
interface DeclaredEmbedding {
  readonly dimensions: number
  readonly price: { readonly in: number; readonly currency: string }
}

/** Whether a driver calls a model on this machine, whose address takes the place of a key. */
export const runsHere = (model: ModelDriver): boolean =>
  model.url !== undefined && model.hosted !== true

const PREFIX = '@baori/model-'

function driverOf(root: string, name: string): ModelDriver[] {
  const block = installed(root, name)?.manifest.baori as
    (ModelDriver & { readonly kind?: string }) | undefined
  return block?.kind === 'model' ? [block] : []
}

/** The model drivers a project depends on, read from each @baori/model-* package.json. */
export function modelDrivers(root: string): ModelDriver[] {
  return dependencyNames(root)
    .filter((name) => name.startsWith(PREFIX))
    .flatMap((name) => driverOf(root, name))
}

/**
 * A model driver as the connections build knows it: one secret key setting, and for a hosted
 * driver the host of its url joined to the connection's hosts, so the guard reaches only there.
 */
export function asDriver(model: ModelDriver): Driver {
  const settings = [model.url, model.key].filter((one): one is string => one !== undefined)
  const hosted = model.hosted === true && model.url !== undefined
  return {
    name: model.driver,
    accepts: hosted ? [...settings, 'hosts'] : settings,
    needs: settings.slice(0, 1),
    hosts: hosted,
    secret: (setting) => setting === model.key,
    fake: 'optional',
    ...(hosted && { address: model.url, offMachine: true as const }),
  }
}
