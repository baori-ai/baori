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

export function skillBadReference(agent: string, step: string, skill: string): BuildError {
  return new BuildError(
    'skill-bad-reference',
    `${agent} names the skill ${skill} for step ${step}, which is not a name and a version. Write it ` +
      'as <name>@<version>, such as refund-replies@1.0.0.',
  )
}

export function skillMissing(
  agent: string,
  step: string,
  { skill, file }: { skill: string; file: string },
): BuildError {
  return new BuildError(
    'skill-missing',
    `${agent} names the skill ${skill} for step ${step}, and its module folder holds no ${file}. Make it ` +
      'with baori make:skill, or name a skill that is there.',
  )
}

export function skillOtherVersion(
  agent: string,
  step: string,
  { skill, file, found }: { skill: string; file: string; found: string },
): BuildError {
  return new BuildError(
    'skill-other-version',
    `${agent} names the skill ${skill} for step ${step}, and ${file} is version ${found}. Read what ` +
      'changed, then name that version, or put the named one back.',
  )
}

export function skillUnreadable(file: string, why: string): BuildError {
  return new BuildError(
    'skill-unreadable',
    `Baori cannot read the skill ${file}: ${why}. It starts with a --- block that holds name, ` +
      "description and metadata.version, such as version: '1.0.0', and its text follows.",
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

export function embeddingMeaningUndeclared(set: string, embedding: string): BuildError {
  return new BuildError(
    'embedding-meaning-undeclared',
    `${set} is pinned to the embedding model ${embedding}, but no installed storage driver declares ` +
      'meaning search. Add a storage driver that declares meaning, or remove embedding to search by words only.',
  )
}

export function shapingUnknownList(set: string, list: string): BuildError {
  return new BuildError(
    'shaping-unknown-list',
    `${set} shapes its results with the model list ${list}, which ${MODELS_FILE} does not list. ` +
      `Add ${list} there, or name a listed model in modelShaping.`,
  )
}

/** A callback or batch mode on a step whose answer streams live to a person. */
export function modeBreaksLive(step: string, mode: string): BuildError {
  return new BuildError(
    'model-mode-breaks-live',
    `${step} asks for mode ${mode}, but its output is public, so its answer streams live to a person ` +
      'reading as it comes, and a parked call would break that. Remove the mode, or set it to live.',
  )
}

/** A batch mode before batch jobs are built. */
export function modeBatchNotBuilt(step: string): BuildError {
  return new BuildError(
    'model-mode-batch-not-built',
    `${step} asks for mode batch, but the guard does not run model batch jobs yet. Remove the mode, ` +
      'or set it to live or callback.',
  )
}
