import type { DataClass } from '../steps/types.js'

/** One source of a knowledge set, as the plan carries it. */
export interface SourceSpec {
  readonly kind: 'folder' | 'connection'
  readonly location: string
  readonly connection?: string
  readonly dataClass?: DataClass
}

/** A source written on a knowledge class; .dataClass() makes it stricter than its set. */
export class Source {
  readonly spec: SourceSpec

  constructor(spec: SourceSpec) {
    this.spec = spec
  }

  /** The data class of everything this source gives, stricter than the set's, never looser. */
  dataClass(cls: DataClass): Source {
    return new Source({ ...this.spec, dataClass: cls })
  }
}

/** A folder in the app: folder('knowledge/policies'). A plain string in from says the same. */
export function folder(path: string): Source {
  return new Source({ kind: 'folder', location: path })
}

/** A place inside a connection whose connector offers the source ability: source('drive', 'Policies'). */
export function source(connection: string, location: string): Source {
  return new Source({ kind: 'connection', location, connection })
}

/** What from takes: a folder path, folder(...) or source(...). */
export type SourceLine = string | Source
