import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

import { modelsFormat, walkPlan, type Connections, type Model, type Models } from '@baori/contract'

import {
  embeddingUndeclared,
  modelConnection,
  modelCurrency,
  modelUnanswered,
  modelUndeclaredId,
  modelUnknownDriver,
  modelUnpriced,
  promptMissing,
  shapingUnknownList,
} from '../errors/config/models.js'
import type { ModelEntry, ModelSpecs } from './define-models.js'
import type { ModelDriver, OpenModel } from './registry.js'
import { skillText, type PlannedAgent } from './skill/skill-text.js'

/** What compiling the models reads: config/models.ts, the installed drivers, the connections and the plans. */
export interface ModelsInput {
  readonly specs: ModelSpecs
  readonly drivers: readonly ModelDriver[]
  readonly connections: Connections
  readonly agents: readonly PlannedAgent[]
}

const specOf = (entry: ModelEntry): Exclude<ModelEntry, string> =>
  typeof entry === 'string' ? { model: entry } : entry

/** The model a driver declares under an id, or what any id gets for a driver whose ids the owner lists. */
function declaredOf(
  driver: ModelDriver,
  id: string,
  at: { name: string; model: string },
): OpenModel {
  const declared = driver.models[id] ?? driver.open
  if (declared === undefined) throw modelUndeclaredId(at.name, at.model, Object.keys(driver.models))
  return declared
}

function modelOf(input: ModelsInput, name: string, entry: ModelEntry): Model {
  const spec = specOf(entry)
  const [driverName = '', id = ''] = spec.model.split(/:(.*)/su)
  const driver = input.drivers.find((one) => one.driver === driverName)
  if (driver === undefined) throw modelUnknownDriver(name, spec.model)
  const declared = declaredOf(driver, id, { name, model: spec.model })
  const connection = spec.connection ?? driver.driver
  if (input.connections.connections[connection]?.driver !== driver.driver)
    throw modelConnection(name, connection, driver.driver)
  const price = spec.price ?? declared.price
  if (price === undefined) throw modelUnpriced(name, spec.model)
  return {
    driver: driver.driver,
    connection,
    model: id,
    maxTokens: spec.maxTokens ?? declared.maxTokens,
    price: { ...price },
  }
}

function promptText(one: PlannedAgent, path: string, prompt: string): string {
  const file = join(one.folder, prompt)
  if (!existsSync(file)) throw promptMissing(one.agent, path, prompt)
  return readFileSync(file, 'utf8')
}

function checkAgent(one: PlannedAgent, models: Models): [string, string][] {
  const prompts: [string, string][] = []
  const budget = one.plan.budget?.run?.money?.currency
  walkPlan(one.plan, (step, path) => {
    if (step.kind !== 'ai') return
    const listed = models.models[step.model]
    if (listed === undefined) throw modelUnanswered(one.agent, path, step.model)
    const priced = (model: { price: { in: number; out: number } }): boolean =>
      model.price.in > 0 || model.price.out > 0
    const clash = listed.find(
      (model) => budget !== undefined && priced(model) && model.price.currency !== budget,
    )
    if (clash !== undefined && budget !== undefined)
      throw modelCurrency({
        agent: one.agent,
        name: step.model,
        model: `${clash.driver}:${clash.model}`,
        price: clash.price.currency,
        budget,
      })
    const { prompt, skill } = step
    const texts = [
      ...(skill === undefined ? [] : [skillText(one, path, skill)]),
      ...(prompt === undefined ? [] : [promptText(one, path, prompt)]),
    ]
    if (texts.length > 0) prompts.push([step.step, texts.join('\n\n')])
  })
  return prompts
}

type Embeddings = NonNullable<Models['embeddings']>

/** The embedding model a knowledge set is pinned to, as its driver declares it, called on the driver's connection. */
function embeddingOf(input: ModelsInput, set: string, pinned: string): Embeddings[string] {
  const [driverName = '', id = ''] = pinned.split(/:(.*)/su)
  const driver = input.drivers.find((one) => one.driver === driverName)
  const declared = driver?.embeddings?.[id]
  if (driver === undefined || declared === undefined) throw embeddingUndeclared(set, pinned)
  if (input.connections.connections[driver.driver]?.driver !== driver.driver)
    throw modelConnection(set, driver.driver, driver.driver)
  const price = { in: declared.price.in, currency: declared.price.currency }
  return {
    driver: driver.driver,
    connection: driver.driver,
    model: id,
    dimensions: declared.dimensions,
    price,
  }
}

/** The embedding models the plans' knowledge sets are pinned to, each checked, and every shaping list known. */
function embeddingsOf(input: ModelsInput, models: Models): Embeddings {
  const found: Embeddings = {}
  for (const one of input.agents)
    walkPlan(one.plan, (step) => {
      if (step.kind !== 'knowledge') return
      if (step.modelShaping === true && models.models[step.shapingModels ?? ''] === undefined)
        throw shapingUnknownList(step.set, step.shapingModels ?? '')
      if (step.embedding !== undefined)
        found[step.embedding] = embeddingOf(input, step.set, step.embedding)
    })
  return found
}

/** Compiles config/models.ts to the file the guard reads, checking every name, driver, id, price and prompt. */
export function compileModels(input: ModelsInput): Models {
  const names = Object.keys(input.specs).sort()
  const models: Models = {
    format: modelsFormat,
    models: Object.fromEntries(
      names.map((name) => [name, (input.specs[name] ?? []).map((e) => modelOf(input, name, e))]),
    ) as Models['models'],
    prompts: {},
  }
  const prompts = input.agents.flatMap((one) => checkAgent(one, models))
  const embeddings = embeddingsOf(input, models)
  return {
    ...models,
    prompts: Object.fromEntries(prompts.sort(([a], [b]) => (a < b ? -1 : 1))),
    ...(Object.keys(embeddings).length > 0 && { embeddings }),
  }
}
