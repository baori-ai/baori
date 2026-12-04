import { readFileSync } from 'node:fs'
import type { ServerResponse } from 'node:http'
import { join } from 'node:path'

import { controlTable } from '@baori/contract'

import { packageRoot } from './bundle-support.js'
import type { FakeOptions } from './fake-guard.js'

/** The learned entries the guard gives, each also read back as its own versions. */
export interface LearnedOptions {
  readonly learned?: readonly { readonly id: string }[]
}

export interface Scripted {
  readonly status: number
  readonly body: object
}

const TYPES: Readonly<Record<string, string>> = {
  '.js': 'text/javascript',
  '.css': 'text/css',
  '.html': 'text/html',
  '.woff2': 'font/woff2',
  '.ttf': 'font/ttf',
}

export const sendFile = (path: string, response: ServerResponse, policy?: string): void => {
  const file = path === '/' ? 'index.html' : path.slice(1)
  const type = TYPES[file.slice(file.lastIndexOf('.'))] ?? 'text/plain'
  response.writeHead(200, {
    'content-type': type,
    ...(policy === undefined ? {} : { 'content-security-policy': policy }),
  })
  response.end(readFileSync(join(packageRoot, 'static', file)))
}

export const send = (response: ServerResponse, { status, body }: Scripted): void => {
  response.writeHead(status, { 'content-type': 'application/json' })
  response.end(JSON.stringify(body))
}

const emptyBoard = {
  empty: true,
  groups: [],
  kinds: [],
  stuck: [],
  stuckAll: 0,
  unhandled: [],
  joinFlags: 0,
  queued: 0,
}

const learnedOf = (options: FakeOptions): readonly { readonly id: string }[] =>
  options.learned ?? []

/** One learned entry's versions: the entries given whose id the path names. */
const versionsOf = (options: FakeOptions, pathname: string): object => ({
  versions: learnedOf(options).filter(({ id }) => pathname.includes(id)),
})

/** The guard's answer to a read: the lists it holds, a search when one is scripted, or the run. */
export const answerOf = (
  options: FakeOptions,
  lists: { readonly runs: readonly object[]; readonly samples: readonly unknown[] } & Readonly<
    Record<'approvals' | 'parked', readonly object[]>
  >,
  { pathname, searchParams }: URL,
): object => {
  const { plan } = options
  if (pathname.endsWith('/versions')) return versionsOf(options, pathname)
  if (pathname === '/api/runs' && searchParams.size > 0 && options.search !== undefined)
    return options.search(searchParams)
  const answers: Readonly<Record<string, object>> = {
    '/api/agents': {
      agents: [{ agent: plan.agent, digest: 'd1', title: plan.title }],
      mode: options.mode ?? 'fakes',
      allowRemote: options.allowRemote ?? false,
    },
    [`/api/agents/${plan.agent}`]: {
      agent: plan.agent,
      digest: 'd1',
      plan,
      samples: lists.samples,
    },
    '/api/runs': { runs: lists.runs },
    '/api/approvals': { approvals: lists.approvals },
    '/api/parked': { parked: lists.parked },
    '/api/runs/codes': { codes: options.codes ?? [] },
    '/api/learning/learned': { entries: learnedOf(options), cursor: '' },
    '/api/brain/board': emptyBoard,
    '/api/controls': { state: { action: 'none', revision: 0 }, table: controlTable },
    ...(options.stepTests === undefined
      ? {}
      : { '/api/step-tests': { results: options.stepTests } }),
  }
  return (
    answers[pathname] ?? { run: { id: 'run_fake', status: 'running', agent: plan.agent }, plan }
  )
}
