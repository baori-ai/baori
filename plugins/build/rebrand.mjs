// Puts the bundled Paqad's agents, skills and bin under Baori's name, modelled on Paqad's own brandAgentText. The
// CLI name paqad-ai, .paqad/ paths, PAQAD_ variables and the tools: and model: lines stay byte for byte. The stage-agent
// matchers are rebuilt from the stage list by stageAgentMatchers, modelled on Paqad's builder of the same name, never
// by a blind replace, and a pinned Paqad whose agents or matchers the build does not know is refused.
import { refuse } from './common.mjs'

/** The names the bundle carries, from plugins/baori/plugin.json. */
export const BRAND = Object.freeze({ displayName: 'Baori', namespace: 'baori', prefix: 'baori-' })

const OLD_PREFIX = 'paqad-'
// A name only counts as one when no path, word, sigil or dash runs into it.
const SLASH_COMMAND = /(?<![\w./])\/paqad:(?=[a-z])/gu
const NAMESPACE_REF = /(?<![./\w$@-])paqad:(?=[a-z])/gu
const PREFIX_REF = /(?<![./\w$@-])paqad-(?!ai\b)(?=[a-z])/gu
const NAME_WORD = /(?<![./\w$@-])[Pp]aqad(?![\w@-]|:[a-z])/gu
const PLUGIN_ID = /(?<![./\w$@-])paqad@eliyce/gu
const DATA_DIR = /(plugins[/\\]data[/\\])paqad-eliyce/gu
const KEPT_LINE = /^(?:tools|model):/u

// The /paqad onboard tray lives in Paqad's band module, which the bundle drops: the onboard skill stops pointing at it.
const TRAY_ANSWER = /(?:takes |(from ))the \/paqad onboard tray answer or /gu
const AFTER_TRAY = /,? after the \/paqad onboard tray(?=[ ,.])/gu

const brandLine = (line, brand) =>
  KEPT_LINE.test(line)
    ? line
    : line
        .replace(PLUGIN_ID, () => `${brand.namespace}@eliyce`)
        .replace(SLASH_COMMAND, () => `/${brand.namespace}:`)
        .replace(NAMESPACE_REF, () => `${brand.namespace}:`)
        .replace(PREFIX_REF, () => brand.prefix)
        .replace(NAME_WORD, () => brand.displayName)

/** Rewrites Paqad's agent, skill or message text for Baori's names, line by line. */
export const rebrandText = (text, brand = BRAND) =>
  text
    .split('\n')
    .map((line) => brandLine(line, brand))
    .join('\n')

/** An agent file: name:, description and body rewritten, the tools: and model: lines kept. */
export const rebrandAgent = (text, brand = BRAND) => rebrandText(text, brand)

/** paqad-checks.md becomes baori-checks.md; any other name stays. */
export const agentFileName = (name, brand = BRAND) =>
  name.startsWith(OLD_PREFIX) ? `${brand.prefix}${name.slice(OLD_PREFIX.length)}` : name

/** A skill: no /paqad tray, Baori's names, and for Codex no Claude Code wording. */
export function rebrandSkill(text, host, brand = BRAND) {
  const untrayed = text.replace(TRAY_ANSWER, (_all, from) => from ?? '').replace(AFTER_TRAY, '')
  const branded = rebrandText(untrayed, brand)
  if (host !== 'codex') return branded
  return branded
    .replaceAll('Claude Code: ', '')
    .replaceAll('Claude Code with a project folder open', 'Codex with a project folder open')
}

/** The bin's data folder fallback becomes plugins/data/baori-eliyce. */
export const rebrandBin = (text, brand = BRAND) =>
  text.replace(DATA_DIR, (_all, dir) => `${dir}${brand.namespace}-eliyce`)

/** The stage list: every agent the build knows Paqad ships, without the paqad- prefix. */
export const STAGE_AGENTS = Object.freeze([
  'planning',
  'specification',
  'development',
  'review',
  'checks',
  'documentation-sync',
  'expert',
  'chief-architect',
  'assessor',
  'improver',
  'adjudicator',
  'choice-finder',
  'onboarding-docs',
  'onboarding-modules',
  'onboarding-rules',
  'onboarding-analyze',
  'onboarding-scripts',
])

const PAQAD = Object.freeze({ namespace: 'paqad', prefix: 'paqad-' })
export const UPDATE =
  'Update the stage list (STAGE_AGENTS in plugins/build/rebrand.mjs) for the pinned Paqad, then build again.'

const escapeRegex = (text) => text.replace(/[.*+?^${}()|[\]\\]/gu, '\\$&')

/** The leading part every stage-agent matcher shares, as Paqad's stageAgentMatchers writes it. */
const leadOf = (naming) => `^(${escapeRegex(naming.namespace)}:)?${escapeRegex(naming.prefix)}`

/** A stage alternation as a tree: plain names and one level of groups, such as onboarding-(docs|rules). */
const alternation = (items) =>
  items
    .map((one) => (typeof one === 'string' ? one : `${one.lead}(${one.names.join('|')})`))
    .join('|')

/** The matchers for one naming: the catch-all and the stage list, the same shape as Paqad's. */
export function stageAgentMatchers(naming, items) {
  const lead = leadOf(naming)
  return { stageAgent: lead, stages: `${lead}(${alternation(items)})$` }
}

function splitTop(text) {
  const parts = []
  let depth = 0
  let start = 0
  for (const [at, char] of [...text].entries()) {
    if (char === '(') depth += 1
    if (char === ')') depth -= 1
    if (char === '|' && depth === 0) {
      parts.push(text.slice(start, at))
      start = at + 1
    }
  }
  return [...parts, text.slice(start)]
}

/** Reads a stage alternation back into its tree, or undefined when it is not a shape the build knows. */
function parseStages(text) {
  const items = []
  for (const part of splitTop(text)) {
    const group = /^([a-z-]*)\(([a-z|-]+)\)$/u.exec(part)
    if (group !== null) items.push({ lead: group[1], names: group[2].split('|') })
    else if (/^[a-z][a-z-]*$/u.test(part)) items.push(part)
    else return undefined
  }
  return items
}

const namesOf = (items) =>
  items.flatMap((one) =>
    typeof one === 'string' ? [one] : one.names.map((name) => `${one.lead}${name}`),
  )

/** Refuses an agent set the stage list does not know. Takes Paqad's agent names (paqad-checks or paqad-checks.md). */
export function checkAgents(agents, stages = STAGE_AGENTS) {
  for (const agent of agents) {
    const name = agent.replace(/\.md$/u, '')
    if (!name.startsWith(PAQAD.prefix) || !stages.includes(name.slice(PAQAD.prefix.length)))
      refuse(`The pinned Paqad ships the agent ${name}, which the build does not know. ${UPDATE}`)
  }
}

/** The rebuilt matcher for one of Paqad's, or a refusal naming it. Matchers that name no agent stay. */
export function rebuildMatcher(matcher, { stages, agents }) {
  if (!/paqad/iu.test(matcher)) return matcher
  const lead = leadOf(PAQAD)
  if (matcher === lead) return stageAgentMatchers(BRAND, []).stageAgent
  const body =
    matcher.startsWith(`${lead}(`) && matcher.endsWith(')$')
      ? matcher.slice(lead.length + 1, -2)
      : ''
  const items = parseStages(body)
  if (items === undefined)
    refuse(
      `The pinned Paqad has the hook matcher ${matcher}, a shape the build does not know. ${UPDATE}`,
    )
  for (const name of namesOf(items)) {
    if (
      !stages.includes(name) ||
      (agents !== undefined && !agents.includes(`${PAQAD.prefix}${name}`))
    )
      refuse(
        `The hook matcher ${matcher} names the agent paqad-${name}, which is not in the stage list or the package. ${UPDATE}`,
      )
  }
  return stageAgentMatchers(BRAND, items).stages
}
