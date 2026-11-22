import { BuildError } from '../errors/BuildError.js'

/** The catalog entries the learning settings raise. errors/codes.ts spreads them into the catalog. */
export const learningCodes = [
  'learning-unknown-connection',
  'learning-surprising-no-tuners',
  'learning-bad-surprising',
  'learning-bad-agents',
  'learning-bad-zone',
  'learning-outside-file',
] as const

const raised = (code: (typeof learningCodes)[number], message: string): BuildError =>
  new BuildError(code, message)

const listed = (names: readonly string[]): string =>
  names.length === 0 ? 'none' : names.join(', ')

/** The tickets setting names a connection config/connections.ts does not hold. */
export function unknownTicketConnection(name: string, known: readonly string[]): BuildError {
  return raised(
    'learning-unknown-connection',
    `config/learning.ts sends tickets to the connection ${name}, which config/connections.ts does not hold. ` +
      `The connections are: ${listed(known)}. Name one of them, or leave tickets out so the brief is shown on the console.`,
  )
}

/** A per-agent surprising setting with no role named to tune it. */
export function surprisingWithoutTuners(agents: readonly string[]): BuildError {
  return raised(
    'learning-surprising-no-tuners',
    `config/learning.ts tunes what is surprising for ${listed(agents)}, but names no role in tuners. Only the ` +
      `roles named in tuners may tune it. Add tuners: ['owner'], or remove surprising.`,
  )
}

/** A surprising setting that is not an anomaly factor above 1 or a list of known signals. */
export function badSurprising(agent: string, why: string): BuildError {
  return raised('learning-bad-surprising', `config/learning.ts surprising for ${agent} ${why}.`)
}

/** The agents setting is neither "all" nor a list of agent names. */
export function badAgents(why: string): BuildError {
  return raised(
    'learning-bad-agents',
    `config/learning.ts agents ${why}. Write agents: 'all' or a list of agent names such as ['refund'].`,
  )
}

/** The zone of the schedule is not a time zone. */
export function badZone(zone: string): BuildError {
  return raised(
    'learning-bad-zone',
    `config/learning.ts zone ${JSON.stringify(zone)} is not a time zone. Write one such as 'Europe/Amsterdam'.`,
  )
}

/** defineLearning was called in a config file other than config/learning.ts. */
export function outsideFile(file: string): BuildError {
  return raised(
    'learning-outside-file',
    `${file} calls defineLearning, which belongs in config/learning.ts. Move the call there.`,
  )
}
