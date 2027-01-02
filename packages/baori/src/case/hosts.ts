/**
 * Which agent hosts may save a real case. A real case needs proof that the scrub hook read the messages of its session
 * (host-proof.ts), and each host has one switch that stays closed until a dated try shows that this proof holds there.
 * While it is closed, a real case is never saved from that host and the person is asked for a made-up one.
 */

/** The hosts a person may ask for a case from. */
export const caseHosts = ['claude', 'codex', 'gemini'] as const

/** One host. */
export type CaseHost = (typeof caseHosts)[number]

/** The hosts that can have the scrub hook. */
export type ProvenHost = Exclude<CaseHost, 'gemini'>

/** True for each host whose proof a dated try has shown. */
export type HostSwitches = Readonly<Record<ProvenHost, boolean>>

/**
 * The switches. The tries are in docs/design/spike-s1-sandbox.md.
 *
 * - codex, 1 January 2027: a call carries the session id, and a command in the sandbox cannot write to ~/.baori. Not
 *   proven: that the id is the one of the hook, and that the hook can write to ~/.baori.
 * - claude, 1 January 2027: not proven that the session of the save is the session of the hook.
 */
export const hostSwitches: HostSwitches = { codex: false, claude: false }

/**
 * The host a client names itself as, or nothing for one Baori does not know. A name that holds Codex counts as Codex,
 * whatever else it holds.
 */
export function hostOfClient(client: string | undefined): ProvenHost | undefined {
  if (client === undefined) return undefined
  if (/codex/iu.test(client)) return 'codex'
  return /^claude[- ]code\b/iu.test(client) ? 'claude' : undefined
}

/** What a host that gives no proof of the scrub hook says instead of saving a real case. */
export const madeUpCaseSentence =
  'This host cannot scrub your words before they are saved. Describe the case with made-up names, emails, numbers and addresses, then save it with baori case:add --made-up-of <case id>.'
