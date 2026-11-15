import { BuildError } from '../BuildError.js'

const MODELS_FILE = 'config/models.ts'

export function modelUnanswered(agent: string, step: string, name: string): BuildError {
  return new BuildError(
    'model-unanswered',
    `${agent} asks the model ${name} at step ${step}, which ${MODELS_FILE} does not list. ` +
      `Add ${name}: ['anthropic:<model-id>'] there, or name a listed model in agent.yaml.`,
  )
}

export function modelUnknownDriver(name: string, model: string): BuildError {
  return new BuildError(
    'model-unknown-driver',
    `${MODELS_FILE} lists ${model} under ${name}, whose driver no installed @baori/model-* ` +
      'package declares. Add the driver package to package.json, or name an installed driver.',
  )
}

export function modelUnpriced(name: string, model: string): BuildError {
  return new BuildError(
    'model-unpriced',
    `${MODELS_FILE} lists ${model} under ${name}, and its driver has no price for it. ` +
      `State its price: { model: '${model}', price: { in, out, currency } }; zero is allowed.`,
  )
}

export function modelUndeclaredId(
  name: string,
  model: string,
  known: readonly string[],
): BuildError {
  return new BuildError(
    'model-undeclared-id',
    `${MODELS_FILE} lists ${model} under ${name}, which its driver does not declare. ` +
      `Pin one of ${known.join(', ')}; an alias such as -latest can change under a run.`,
  )
}

export function modelConnection(name: string, connection: string, driver: string): BuildError {
  return new BuildError(
    'model-connection',
    `${MODELS_FILE} calls ${name} through the connection ${connection}, which ` +
      `config/connections.ts does not declare with the driver ${driver}. Add ${connection}: ` +
      `{ driver: '${driver}', key: env('<KEY>') } there.`,
  )
}

export interface CurrencyClash {
  readonly agent: string
  readonly name: string
  readonly model: string
  readonly price: string
  readonly budget: string
}

export function modelCurrency(clash: CurrencyClash): BuildError {
  return new BuildError(
    'model-currency',
    `${MODELS_FILE} prices ${clash.model} under ${clash.name} in ${clash.price}, but ` +
      `${clash.agent} budgets in ${clash.budget}. Give it price: { in, out, currency: ` +
      `'${clash.budget}' } so the run total adds up.`,
  )
}

export function promptMissing(agent: string, step: string, prompt: string): BuildError {
  return new BuildError(
    'prompt-missing',
    `${agent} names the prompt ${prompt} for step ${step}, and no such file is in its module ` +
      'folder. Write the prompt there, or name the file that holds it.',
  )
}

export function modelsOutsideFile(file: string): BuildError {
  return new BuildError(
    'models-outside-file',
    `${file} calls defineModels, which belongs in ${MODELS_FILE} alone. Move the call there.`,
  )
}

export function embeddingUndeclared(set: string, embedding: string): BuildError {
  return new BuildError(
    'embedding-undeclared',
    `${set} is pinned to the embedding model ${embedding}, which no installed @baori/model-* package ` +
      'declares. Pin one its driver lists under embeddings, such as openai:text-embedding-3-small, or ' +
      'remove embedding to search by words only.',
  )
}

export function shapingUnknownList(set: string, list: string): BuildError {
  return new BuildError(
    'shaping-unknown-list',
    `${set} shapes its results with the model list ${list}, which ${MODELS_FILE} does not list. ` +
      `Add ${list} there, or name a listed model in modelShaping.`,
  )
}
