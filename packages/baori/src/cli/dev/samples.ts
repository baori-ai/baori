import {
  existsSync,
  mkdirSync,
  readdirSync,
  readFileSync,
  renameSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { dirname, join } from 'node:path'

import { badSamples } from '../../errors/cli.js'
import type { Project } from '../../project/load-project.js'

/** What the printed command starts: an agent, and its first sample when it has one. */
export interface StartChoice {
  readonly agent: string
  readonly sample?: unknown
}

function parsedJson(root: string, file: string): unknown {
  try {
    return JSON.parse(readFileSync(join(root, file), 'utf8')) as unknown
  } catch {
    throw badSamples(file, 'is not valid JSON')
  }
}

function samplesOf(project: Project, agent: string): readonly unknown[] | undefined {
  const file = join(dirname(project.manifestFile(agent)), 'samples.json')
  if (!existsSync(join(project.root, file))) return undefined
  const samples = parsedJson(project.root, file)
  if (!Array.isArray(samples) || samples.length === 0) {
    throw badSamples(file, 'is not a non-empty array')
  }
  return samples as readonly unknown[]
}

/**
 * The first sample of the first agent in sorted order that has a samples.json, or the first agent
 * with no sample. Every file is read, so a bad one stops dev whichever agent it sits under. A sample
 * is not held to the input schema here: the guard answers a bad one with a 400 naming the field,
 * before any run exists.
 */
export function startChoiceOf(project: Project): StartChoice {
  const found = project.agents.flatMap((agent) => {
    const samples = samplesOf(project, agent)
    return samples === undefined ? [] : [{ agent, sample: samples[0] }]
  })
  return found[0] ?? { agent: project.agents[0] ?? '' }
}

/** Every agent's samples, read and checked, so a bad file stops a rebuild before anything changes. */
export type ProjectSamples = ReadonlyMap<string, readonly unknown[]>

export function projectSamples(project: Project): ProjectSamples {
  return new Map(
    project.agents.flatMap((agent) => {
      const samples = samplesOf(project, agent)
      return samples === undefined ? [] : [[agent, samples] as const]
    }),
  )
}

/**
 * Makes <folder> hold exactly these samples, as <agent>.json, for the guard to hand to the view. Each
 * file lands by rename, so a read at any moment finds a whole file and never a gap.
 */
export function writeSamples(samples: ProjectSamples, folder: string): void {
  mkdirSync(folder, { recursive: true })
  for (const [agent, held] of samples) {
    const next = join(folder, `.${agent}.json.next`)
    writeFileSync(next, JSON.stringify(held))
    renameSync(next, join(folder, `${agent}.json`))
  }
  const kept = new Set([...samples.keys()].map((agent) => `${agent}.json`))
  for (const name of readdirSync(folder)) {
    if (!kept.has(name)) rmSync(join(folder, name), { force: true })
  }
}
