import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

import { walkPlan, type Plan } from '@baori/contract'

import {
  skillBadReference,
  skillMissing,
  skillOtherVersion,
  skillUnreadable,
} from '../../errors/config/models.js'
import { yamlOf } from '../../project/yaml-text.js'

/** One built agent: its plan and the module folder its prompt and skill files are read from. */
export interface PlannedAgent {
  readonly agent: string
  readonly plan: Plan
  readonly folder: string
}

const REFERENCE = /^([a-z][a-z0-9-]{0,62})@([0-9]+\.[0-9]+\.[0-9]+)$/u
const PARTS = /^---\r?\n(.*?)\r?\n---\r?\n(.*)$/su

const recordOf = (value: unknown): Readonly<Record<string, unknown>> =>
  typeof value === 'object' && value !== null ? (value as Record<string, unknown>) : {}

function partsOf(file: string, text: string): { name: unknown; version: unknown; body: string } {
  const [, front, body = ''] = PARTS.exec(text) ?? []
  if (front === undefined) throw skillUnreadable(file, 'it does not start with a --- block')
  const head = recordOf(yamlOf(front, (problem) => skillUnreadable(file, problem)))
  return { name: head.name, version: recordOf(head.metadata).version, body: body.trim() }
}

/**
 * The text of the skill a step names, read from skills/<name>/SKILL.md of the agent's module folder. It must be the
 * named version: another one, or no file, stops the build and names the skill.
 */
export function skillText(one: PlannedAgent, path: string, skill: string): string {
  const [, name, version] = REFERENCE.exec(skill) ?? []
  if (name === undefined || version === undefined) throw skillBadReference(one.agent, path, skill)
  const file = join('skills', name, 'SKILL.md')
  const at = join(one.folder, file)
  if (!existsSync(at)) throw skillMissing(one.agent, path, { skill, file })
  const found = partsOf(file, readFileSync(at, 'utf8'))
  if (found.name !== name) throw skillUnreadable(file, `its name is not ${name}`)
  if (typeof found.version !== 'string')
    throw skillUnreadable(file, 'it has no metadata.version in quotes')
  if (found.version !== version)
    throw skillOtherVersion(one.agent, path, { skill, file, found: found.version })
  if (found.body === '') throw skillUnreadable(file, 'it holds no text')
  return found.body
}

/** Checks every skill the plan of an agent names, also in a project that builds no models. */
export function checkSkills(one: PlannedAgent): void {
  walkPlan(one.plan, (step, path) => {
    if (step.kind === 'ai' && step.skill !== undefined) skillText(one, path, step.skill)
  })
}
