import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { join } from 'node:path'

import type { Driver } from '../connections/drivers.js'
import type { ModelPrice } from './define-models.js'

/** A model the driver package declares: its most output tokens and default price. */
export interface DeclaredModel {
  readonly maxTokens: number
  readonly price: ModelPrice
}

/** A model driver as its package's baori block declares it. Nothing in the package is run. */
export interface ModelDriver {
  readonly driver: string
  readonly key: string
  readonly env: string
  readonly version: string
  readonly models: Readonly<Record<string, DeclaredModel>>
}

const PREFIX = '@baori/model-'

interface Manifest {
  readonly dependencies?: Readonly<Record<string, string>>
  readonly devDependencies?: Readonly<Record<string, string>>
  readonly baori?: ModelDriver & { readonly kind?: string }
}

function manifestAt(file: string): Manifest {
  try {
    return JSON.parse(readFileSync(file, 'utf8')) as Manifest
  } catch {
    return {}
  }
}

function driverOf(root: string, name: string): ModelDriver[] {
  try {
    const file = createRequire(join(root, 'package.json')).resolve(`${name}/package.json`)
    const block = manifestAt(file).baori
    return block?.kind === 'model' ? [block] : []
  } catch {
    return []
  }
}

/** The model drivers a project depends on, read from each @baori/model-* package.json. */
export function modelDrivers(root: string): ModelDriver[] {
  const own = manifestAt(join(root, 'package.json'))
  const names = Object.keys({ ...own.dependencies, ...own.devDependencies })
  return names
    .filter((name) => name.startsWith(PREFIX))
    .sort()
    .flatMap((name) => driverOf(root, name))
}

/** A model driver as the connections build knows it: one secret key setting and no hosts. */
export function asDriver(model: ModelDriver): Driver {
  return {
    name: model.driver,
    accepts: [model.key],
    needs: [model.key],
    hosts: false,
    secret: (setting) => setting === model.key,
    fake: 'optional',
  }
}
