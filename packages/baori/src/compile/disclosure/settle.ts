import type { AgentManifest, Plan } from '@baori/contract'

import { badDisclosure } from '../../errors/config/project.js'
import type { BaoriConfig } from '../../project/define-config.js'

/** What baori says when the project does not say it in its own words. */
export const SENTENCE = 'This is an AI agent, not a person.'

const LANGUAGE = /^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$/u
const LONGEST = 300
/** What the plan holds of them all, one after another. */
const LONGEST_TOGETHER = 1000
const CONTROL = /\p{Cc}/u

/** Why one rewording cannot be used, or nothing. */
function wrong(language: string, words: unknown): string | undefined {
  if (!LANGUAGE.test(language)) return 'its key is not a language, such as en or nl-BE'
  if (typeof words !== 'string' || words.trim() === '') return 'it is blank'
  if (words.length > LONGEST) return `it is longer than ${String(LONGEST)} characters`
  return CONTROL.test(words) ? 'it is not one line' : undefined
}

/**
 * The words an agent says it is an AI in: the project's own, one sentence per language in the order
 * baori.config.ts gives them, or baori's. All of them are said, since no code can tell which language
 * a person reads. A blank one stops the build.
 */
export function disclosureWords(config: BaoriConfig | undefined): string {
  const given: unknown = config?.disclosure
  if (given === undefined) return SENTENCE
  if (typeof given !== 'object' || given === null || Array.isArray(given)) {
    throw badDisclosure('disclosure', 'it is not an object of one sentence per language')
  }
  const worded = Object.entries(given)
  if (worded.length === 0) throw badDisclosure('disclosure', 'it holds no sentence')
  for (const [language, words] of worded) {
    const why = wrong(language, words)
    if (why !== undefined) throw badDisclosure(`disclosure.${language}`, why)
  }
  const joined = worded.map(([, words]) => String(words).trim()).join(' ')
  const { length } = Array.from(joined)
  if (length > LONGEST_TOGETHER) {
    const why = `its sentences are ${String(length)} characters together and may be ${String(LONGEST_TOGETHER)}`
    throw badDisclosure('disclosure', why)
  }
  return joined
}

type PlanDisclosure = NonNullable<NonNullable<Plan['manifest']>['disclosure']>

/** What the build settled for one agent, and what it tells a person about it. */
export interface Settled {
  readonly disclosure: PlanDisclosure
  readonly notes: readonly string[]
}

function toldOf(name: string, compliance: AgentManifest['compliance'], sentence: string): Settled {
  const { interactsWithPeople: people, aiDisclosure } = compliance ?? {}
  if (people === false) {
    const note = `${name}: it does not say it is an AI agent, because agent.yaml sets compliance.interactsWithPeople to false.`
    return { disclosure: { on: false }, notes: [note] }
  }
  if (aiDisclosure === false) {
    const warning =
      'agent.yaml sets compliance.aiDisclosure to false, so people who talk to this agent are not told it is an AI.'
    return { disclosure: { on: false, warning }, notes: [`${name}: ${warning}`] }
  }
  const note = `${name}: agent.yaml does not set compliance.interactsWithPeople, so the agent tells people "${sentence}" Set it to false for an agent no person talks to.`
  return { disclosure: { on: true, sentence }, notes: people === undefined ? [note] : [] }
}

/** Settles whether an agent says it is an AI. Unset means it does; off is only ever what agent.yaml says. */
export function settle(manifest: AgentManifest, config: BaoriConfig | undefined): Settled {
  const { compliance, name } = manifest
  const told = toldOf(name, compliance, disclosureWords(config))
  if (compliance?.markOutput !== true) return told
  const nothing = `${name}: compliance.markOutput does nothing yet, so what the agent makes carries no mark.`
  return { ...told, notes: [...told.notes, nothing] }
}
