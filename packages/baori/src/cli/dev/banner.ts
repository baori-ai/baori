import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import { walkPlan, type Entries, type Plan } from '@baori/contract'

import { waysBlock } from '../entries/ways-block.js'
import type { StartChoice } from './samples.js'
import { devKey } from './dev-key.js'
import { shellQuote } from './shell-quote.js'

/** What the block prints. */
export interface BannerFacts {
  readonly agents: readonly { readonly name: string; readonly module: string | null }[]
  readonly guardUrl: string
  readonly start: StartChoice
  readonly entries: Entries
  /** True when the guard calls tools live: it refuses the dev key, so the block names an operator key. */
  readonly liveTools?: boolean
  /** The name the answer example uses, as exampleApprover picks it. */
  readonly approver?: string | undefined
}

const operatorKey = '<operator key>'
const noApprover = '<an approver named in config/approvers.ts>'
const openApprover = '<approver>'

/** True when each approval of the plans has a slot for the person, by name or by role. */
function fitsEveryApproval(plans: readonly Plan[], name: string, roles: readonly string[]) {
  let fits = true
  for (const plan of plans)
    walkPlan(plan, (step) => {
      if (step.kind !== 'approval') return
      fits &&= step.approvers.some((slot) => slot === name || roles.includes(slot))
    })
  return fits
}

/**
 * The first approver the build compiled, or undefined when there is no file or no one in it. One whom an approval
 * of the plans would refuse is never named: a marked spot stands there instead.
 */
export function exampleApprover(root: string, plans: readonly Plan[]): string | undefined {
  try {
    const parsed = JSON.parse(readFileSync(join(root, '.baori/approvers.json'), 'utf8')) as {
      people?: Record<string, { roles?: string[] }>
    }
    const [first] = Object.entries(parsed.people ?? {})
    if (first === undefined) return undefined
    const [name, { roles = [] }] = first
    return fitsEveryApproval(plans, name, roles) ? name : openApprover
  } catch {
    return undefined
  }
}

const postCommand = (url: string, body: string, key: string): string =>
  `curl -sS -X POST ${shellQuote(url)} -H ${shellQuote('content-type: application/json')} ` +
  `-H ${shellQuote(`authorization: Bearer ${key}`)} -d ${shellQuote(body)}`

function startBody({ agent, sample }: StartChoice): string {
  const name = JSON.stringify(agent)
  const input = sample === undefined ? '<input>' : JSON.stringify(sample)
  return `{"agent":${name},"input":${input}}`
}

const answerBody = (approver: string): string =>
  `{"decision":"approved","by":${JSON.stringify(approver)},"revision":<revision>}`

const keyLine = (liveTools: boolean): string =>
  liveTools
    ? 'Operator key: this guard calls tools live and refuses the dev key. Make one with ' +
      `baori key:create <name> --can <permission,...>, and put it in place of ${operatorKey} below.`
    : `Dev key: ${devKey} is in use. This guard runs on fakes and accepts it, so Play and the commands below send it.`

/** The block baori dev prints once both processes serve, whole and in this order. */
export function bannerOf({
  agents,
  guardUrl,
  start,
  entries,
  liveTools = false,
  approver,
}: BannerFacts): string {
  const key = liveTools ? operatorKey : devKey
  const runs = `${guardUrl}/api/runs`
  const approvals = `${guardUrl}/api/approvals`
  const slots = approver === openApprover ? ' Use a name the approval lists in its open slots.' : ''
  const marked = start.sample === undefined ? ' Put the input in place of <input>.' : ''
  return [
    '',
    `View: ${guardUrl}/`,
    ...waysBlock(entries),
    'Agents:',
    ...agents.map(({ name, module }) => `  ${name} (${module ?? 'no module'})`),
    keyLine(liveTools),
    'Edits to baori.config.ts, config/ or entries/ apply once saved. Edits under app/ apply after baori build.',
    `Run API: ${runs}`,
    `Start a run${liveTools ? '' : ' on fakes'}:${marked}`,
    `  ${postCommand(runs, startBody(start), key)}`,
    `Watch its events: ${runs}/<runId>/events`,
    '  The <runId> comes from the answer to the command above.',
    `Approvals: ${approvals}`,
    `Answer an approval: <approvalId> and <revision> come from the approvals address.${slots}`,
    `  ${postCommand(`${approvals}/<approvalId>`, answerBody(approver ?? noApprover), key)}`,
  ].join('\n')
}

/** The block for a built project: its approver comes from the compiled file, its key line from the guard's mode. */
export function devBanner(
  built: {
    agents: BannerFacts['agents']
    entries: Entries
    plans: readonly Plan[]
    project: { root: string }
  },
  guardUrl: string,
  mode: { start: StartChoice; liveTools: boolean },
): string {
  const { agents, entries, plans, project } = built
  const approver = exampleApprover(project.root, plans)
  return bannerOf({ agents, guardUrl, entries, approver, ...mode })
}
