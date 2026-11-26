/**
 * Which agent hosts can scrub a case before it is saved. Claude Code runs the scrub hook on every prompt; Codex and
 * Gemini have no such hook yet, so a real case is never saved from them and the person is asked for a made-up one.
 */

/** The hosts a person may ask for a case from. */
export const caseHosts = ['claude', 'codex', 'gemini'] as const

/** One host. */
export type CaseHost = (typeof caseHosts)[number]

/** True when the host has the scrub hook. */
export function hasScrubHook(host: CaseHost): boolean {
  return host === 'claude'
}

/** What a host without the scrub hook says instead of saving a real case. */
export const madeUpCaseSentence =
  'This host cannot scrub your words before they are saved. Describe the case with made-up names, emails, numbers and addresses, then save it with baori case:add --made-up-of <case id>.'
