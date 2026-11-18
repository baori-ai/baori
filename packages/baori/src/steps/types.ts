import type { StandardSchemaV1 } from '@standard-schema/spec'

import type { DataClass, Risk } from '@baori/contract'

/** A schema a step class declares: any Standard Schema, zod by default. */
export type Schema = StandardSchemaV1

/** The value a schema describes. */
export type Infer<S> = S extends StandardSchemaV1 ? StandardSchemaV1.InferOutput<S> : never

/** The input of a step class, for its run method: run({ id }: In<this>). */
export type In<T extends { readonly input: unknown }> = Infer<T['input']>

/** Read or write. A tool with no access is a read. */
export type Access = 'read' | 'write'

/** The operation a tool's reconcile asks about. */
export interface Operation {
  readonly id: string
}

/** Which try of a tool's run this is, and the operation it belongs to on a write. */
export interface Attempt {
  readonly operationId: string | undefined
  readonly attempt: number
  /** The ticket of a slow tool: where the outside job posts its answer, and until when. */
  readonly ticket?: Ticket
}

/** A slow tool's signed one-time address on the front door, open until its deadline. */
export interface Ticket {
  readonly url: string
  readonly deadline: Date
}

/** Driver id to target, the way agent.yaml writes channels: { slack: '#support' }. */
export type Via = Readonly<Record<string, unknown>>

export type { DataClass, Risk }
