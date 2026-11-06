import type { StartChoice } from './samples.js'
import { shellQuote } from './shell-quote.js'

/** What the block prints. */
export interface BannerFacts {
  readonly agents: readonly { readonly name: string; readonly module: string | null }[]
  readonly guardUrl: string
  readonly start: StartChoice
}

const jsonHeader = `-H ${shellQuote('content-type: application/json')}`

const postCommand = (url: string, body: string): string =>
  `curl -sS -X POST ${shellQuote(url)} ${jsonHeader} -d ${shellQuote(body)}`

function startBody({ agent, sample }: StartChoice): string {
  const name = JSON.stringify(agent)
  const input = sample === undefined ? '<input>' : JSON.stringify(sample)
  return `{"agent":${name},"input":${input}}`
}

const answerBody = '{"decision":"approved","by":"<your name>","revision":<revision>}'

/** The block baori dev prints once both processes serve, whole and in this order. */
export function bannerOf({ agents, guardUrl, start }: BannerFacts): string {
  const runs = `${guardUrl}/api/runs`
  const approvals = `${guardUrl}/api/approvals`
  const marked = start.sample === undefined ? ' Put the input in place of <input>.' : ''
  return [
    'Agents:',
    ...agents.map(({ name, module }) => `  ${name} (${module ?? 'no module'})`),
    `Run API: ${runs}`,
    `Start a run on fakes:${marked}`,
    `  ${postCommand(runs, startBody(start))}`,
    `Watch its events: ${runs}/<runId>/events`,
    '  The <runId> comes from the answer to the command above.',
    `Approvals: ${approvals}`,
    'Answer an approval: <approvalId> and <revision> come from the approvals address.',
    `  ${postCommand(`${approvals}/<approvalId>`, answerBody)}`,
    'The living view page arrives in the next step of the build; nothing serves it yet.',
  ].join('\n')
}
