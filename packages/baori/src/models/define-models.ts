/** A price per million tokens in and out, in the agent's budget currency. */
export interface ModelPrice {
  readonly in: number
  readonly out: number
  /** A million input tokens written to the prompt cache; without it they cost the in price. */
  readonly cacheWrite?: number
  /** A million input tokens read from the prompt cache; without it they cost the in price. */
  readonly cacheRead?: number
  readonly currency: string
}

/** One pinned model as config/models.ts names it: driver:model-id, with what it overrides. */
export interface ModelSpec {
  readonly model: string
  readonly connection?: string
  readonly price?: ModelPrice
  readonly maxTokens?: number
}

/** A model in a list: its driver:model-id alone, or with its connection, price or most output tokens. */
export type ModelEntry = string | ModelSpec

/** Each model name agent.yaml uses, with its models in fallback order. */
export type ModelSpecs = Readonly<Record<string, readonly ModelEntry[]>>

const recorded: ModelSpecs[] = []

/** The defineModels calls made since the last take, in order. */
export function takeModels(): ModelSpecs[] {
  return recorded.splice(0)
}

/** Maps the model names agent.yaml uses, such as cheap and strong, to pinned models in config/models.ts. */
export function defineModels<const T extends ModelSpecs>(models: T): T {
  recorded.push(models)
  return models
}
