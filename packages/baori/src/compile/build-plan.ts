import type { AgentManifest } from '@baori/contract'

import { BuildError } from '../errors/BuildError.js'
import { insideSubAgent } from '../errors/flow.js'
import { kebabCase, sentenceCase } from '../names.js'
import type { Agent } from '../steps/Agent.js'
import { bindApprovals } from './binds.js'
import { deadlinesOf } from './config/deadlines.js'
import { notice } from './config/notices.js'
import { cryptoOf } from './config/project-config.js'
import { parkThresholdOf, profileOf, runFolderDaysOf } from './config/park-threshold.js'
import { convertSchema } from './convert-schema.js'
import { settle } from './disclosure/settle.js'
import { untoldNote } from './disclosure/untold.js'
import { flatLines, linesOf } from './lines.js'
import { stampInputTrust } from './memory/input-trust.js'
import { outputReadsOf } from './output.js'
import { resolveLine } from './resolve/line.js'
import type { Inline } from './resolve/request.js'
import { compact, withKey, withSubject, type Fields, type Scope } from './scope.js'
import type { Line, Unit } from './unit.js'

function walk(unit: Unit, lines: readonly Line[], start: Scope): { steps: Fields[]; scope: Scope } {
  const inline: Inline = (agent, line) => inlinePlan(unit, agent, line)
  let scope = start
  const steps: Fields[] = []
  for (const line of lines) {
    const resolved = resolveLine({ unit, line, scope, inline })
    steps.push(resolved.step)
    scope = resolved.keys.reduce((next, [key, schema]) => withKey(next, key, schema), scope)
    if (resolved.subject !== undefined) scope = withSubject(scope, resolved.subject)
  }
  return { steps, scope }
}

function present(fields: Fields): Fields | undefined {
  const kept = Object.entries(fields).filter(([, value]) => value !== undefined)
  return kept.length === 0 ? undefined : Object.fromEntries(kept)
}

/** The agent's promise, word for word from agent.yaml; owner.alerts never reaches the plan. */
function promiseOf(manifest: AgentManifest, disclosure: Fields): Fields | undefined {
  const { job, owner, success, never, riskDrivers } = manifest
  return present({
    job,
    owner: present({ team: owner?.team, person: owner?.person }),
    success,
    never,
    riskDrivers,
    disclosure,
  })
}

/** What a top agent says about being an AI, each thing a person should know about it noted for the build. */
function disclosureOf(unit: Unit, steps: readonly Fields[]): Fields {
  const { disclosure, notes } = settle(unit.manifest, unit.project.config)
  for (const note of notes) notice(note)
  const { sentence } = disclosure
  const untold =
    sentence === undefined ? undefined : untoldNote(unit.manifest.name, steps, sentence)
  if (untold !== undefined) notice(untold)
  return { ...disclosure }
}

/** The park threshold, time profile, run folder days and model callback deadline and stricter crypto setting a top plan carries from baori.config.ts. */
function waitsOf(unit: Unit): Fields {
  const { config } = unit.project
  return {
    parkThreshold: parkThresholdOf(config),
    profile: profileOf(config),
    runFolderDays: runFolderDaysOf(config),
    modelCallback: deadlinesOf(config).modelCallback,
    crypto: cryptoOf(config),
  }
}

/** Builds the plan fields of one agent; the serializer puts the keys in order. */
export function buildPlan(unit: Unit, agent: Agent): Fields {
  const record = agent.flow().record()
  const input = stampInputTrust(
    convertSchema(agent.input, { cls: unit.cls, property: 'input' }, 'input'),
  )
  const output = convertSchema(agent.output, { cls: unit.cls, property: 'output' }, 'output')
  const lines = linesOf(unit, record.nodes)
  const flowKeys = new Set(flatLines(lines).map((line) => line.where.key))
  const { steps, scope } = walk(unit, lines, { input, keys: new Map(), flowKeys })
  const end = { scope, schema: output, line: record.nodes.length + 1 }
  const top = !unit.sub
  return compact({
    plan: 1,
    agent: unit.manifest.name,
    namespace: top ? unit.project.config.namespace : undefined,
    module: top ? unit.project.moduleOf(unit.name) : undefined,
    version: unit.manifest.version,
    title: sentenceCase(unit.cls),
    risk: unit.manifest.risk,
    manifest: top ? promiseOf(unit.manifest, disclosureOf(unit, steps)) : undefined,
    captureContent: top && unit.manifest.data?.captureContent === true ? true : undefined,
    connections: unit.manifest.connections,
    memory: unit.manifest.memory,
    knowledge: unit.manifest.knowledge,
    input,
    output,
    outputReads: outputReadsOf(unit, record, end),
    budget: top ? unit.manifest.budget : undefined,
    ...(top ? waitsOf(unit) : {}),
    steps: bindApprovals(lines, steps),
    onFailed: top ? record.onFailed : undefined,
  })
}

function inlinePlan(parent: Unit, agent: Agent, line: Line): Fields {
  const cls = agent.constructor.name
  const name = kebabCase(cls)
  try {
    const manifest = parent.project.manifest(name)
    const unit: Unit = { ...parent, name, cls, manifest, prefix: `${line.ref}>`, sub: true }
    return buildPlan(unit, agent)
  } catch (error) {
    if (error instanceof BuildError) throw insideSubAgent(line.where, error)
    throw error
  }
}
