import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

import type { RecordedAnswers } from '@baori/contract'

import type { Confirm } from '../../src/cli/connections/confirm.js'
import { main } from '../../src/cli/main.js'
import { keep, said } from '../cli-support.js'
import { create, listed, search, trackerProject, type Ran, type TrackerProject } from './support.js'

/** The person at the terminal in a test: says yes, says no, or is not there. */
export type Person = 'yes' | 'no' | 'none'

/** A tracker project with its two tools pinned, search-issues marked read, and a person. */
export interface Recording extends TrackerProject {
  readonly asked: string[]
  readonly record: (person: Person, ...args: string[]) => Promise<Ran>
  readonly answers: () => RecordedAnswers | undefined
  readonly calls: () => number
}

export const found = { ok: true, result: { structuredContent: { issues: ['ISSUE-7'] } } }

export const made = { ok: true, result: { content: [{ type: 'text', text: 'Made ISSUE-8.' }] } }

export const script = {
  'list tracker': listed(search, create),
  'call tracker search_issues': found,
  'call tracker create_issue': made,
}

const lateParcel = ['tracker', 'search-issues', '--input', '{"query":"late parcel"}']

/** The words of one recording of the read tool. */
export const searching = ['connections:record', ...lateParcel]

/** The words of one recording of the write tool. */
export const creating = [
  ...['connections:record', 'tracker', 'create-issue'],
  ...['--input', '{"title":"Printer on fire"}'],
]

export async function recording(pinned = true): Promise<Recording> {
  const project = trackerProject(`, read: ['search-issues']`)
  project.fake.answers(script)
  if (pinned) await project.build()
  const asked: string[] = []
  const file = join(project.root, '.baori/pinned/tracker.answers.json')
  const terminal = (person: Person) => (): Confirm | undefined =>
    person === 'none'
      ? undefined
      : (question) => {
          asked.push(question)
          return Promise.resolve(person === 'yes')
        }
  return {
    ...project,
    asked,
    answers: () =>
      existsSync(file) ? (JSON.parse(readFileSync(file, 'utf8')) as RecordedAnswers) : undefined,
    calls: () => project.fake.seen().filter(({ verb }) => verb === 'call').length,
    record: async (person, ...args) => {
      const io = keep(project.root)
      const buildGuard = (): Promise<string> => Promise.resolve(project.fake.binary)
      const code = await main(args, io, { buildGuard, terminal: terminal(person) })
      return { code, out: io.lines.join('\n'), err: said(io.errors) }
    },
  }
}
