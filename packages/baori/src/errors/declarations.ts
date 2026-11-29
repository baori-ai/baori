import { BuildError } from './BuildError.js'
import { listed } from './where.js'

/** A class, the agent whose manifest is asked, and that manifest's path relative to the root. */
export interface Declared {
  readonly cls: string
  readonly agent: string
  readonly manifest: string
}

export function missingProperty(cls: string, property: string): BuildError {
  return new BuildError(
    'missing-property',
    `${cls} has no ${property}. Add ${property} = z.object({ ... }) to the class.`,
  )
}

export function invalidSchema(cls: string, property: string, reason: string): BuildError {
  return new BuildError(
    'invalid-schema',
    `${cls} has a ${property} schema that JSON Schema cannot represent (${reason}). Use a ` +
      `Standard Schema such as z.object({ ... }) made of strings, numbers, booleans, enums, ` +
      `arrays and objects.`,
  )
}

/** What an undeclared use names: the yaml name and its section. */
export interface Use {
  readonly name: string
  readonly section: string
}

export function undeclared(declared: Declared, use: Use): BuildError {
  return new BuildError(
    'undeclared',
    `${declared.cls} is used as ${use.name}, but ${declared.manifest} does not declare ` +
      `it. Add ${use.name} under ${use.section}:`,
  )
}

export function writeWithoutAccess(declared: Declared, name: string): BuildError {
  return new BuildError(
    'write-without-access',
    `${declared.cls} is declared as a write (${name}) in ${declared.manifest}, but the ` +
      `class does not say so. Add access = 'write' to ${declared.cls}.`,
  )
}

export function accessNarrowed(declared: Declared, name: string): BuildError {
  return new BuildError(
    'access-narrowed',
    `${declared.cls} writes (access = 'write'), but ${declared.manifest} declares ${name} ` +
      `as a read. Declare ${name} as write under tools:`,
  )
}

/** A host agent.yaml adds that the connection does not list. */
export interface Widening {
  readonly host: string
  readonly connection: string
}

export function manifestWidens(declared: Declared, widening: Widening): BuildError {
  return new BuildError(
    'manifest-widens',
    `${declared.cls} is given the host ${widening.host} in ${declared.manifest}, but ` +
      `connections.${widening.connection} in baori.config.ts does not list it, and agent.yaml ` +
      `may only narrow. Remove the host, or add it to the connection.`,
  )
}

export function noApprovers(declared: Declared, key: string): BuildError {
  return new BuildError(
    'no-approvers',
    `${declared.cls} has no approvers. Add approvers to the class, or under approvals.${key} in ` +
      `${declared.manifest}.`,
  )
}

export function noChannel(declared: Declared, name: string): BuildError {
  return new BuildError(
    'no-channel',
    `${declared.cls} has no channel. Add via to the class, or ${name} under notifications: in ` +
      `${declared.manifest}.`,
  )
}

export function notAStep(cls: string): BuildError {
  return new BuildError(
    'not-a-step',
    `${cls} is not a step. Make it extend Tool, AiStep, CodeStep or Agent.`,
  )
}

export function notAnAgent(name: string, file: string): BuildError {
  return new BuildError(
    'not-an-agent',
    `The export ${name} of ${file} is not an Agent class. Export a class that extends Agent.`,
  )
}

export function moduleFailed(file: string): BuildError {
  return new BuildError(
    'module-failed',
    `${file} could not be loaded: importing it throws. Fix the error it throws when imported, ` +
      'and keep its top level free of work.',
  )
}

/** A connection and a secret whose hosts disagree. */
export interface HostClash {
  readonly connection: string
  readonly hosts: readonly string[]
  readonly secret: string
  readonly secretHosts: readonly string[]
}

export function connectionHosts(declared: Declared, clash: HostClash): BuildError {
  return new BuildError(
    'connection-hosts',
    `Connection ${clash.connection} in config/connections.ts lists the hosts ${listed(clash.hosts)}, ` +
      `but ${declared.manifest} gives ${clash.secret} the hosts ` +
      `${listed(clash.secretHosts)}. Make the hosts of ${clash.connection} match ` +
      `secrets.${clash.secret}.hosts.`,
  )
}

export function subAgentWider(declared: Declared, parent: string, excess: string): BuildError {
  return new BuildError(
    'sub-agent-wider',
    `${declared.cls} may not do more than ${parent}, but ${excess}. Narrow ` +
      `${declared.manifest} so it stays within ${parent}.`,
  )
}

export function missingManifest(agent: string): BuildError {
  return new BuildError(
    'missing-manifest',
    `The agent ${agent} has no agent.yaml. Add it at app/agents/${agent}/agent.yaml or ` +
      `app/<module>/agents/${agent}/agent.yaml. Baori reads nothing deeper.`,
  )
}

export function invalidManifest(file: string, problems: string, cause?: unknown): BuildError {
  return new BuildError(
    'invalid-manifest',
    `${file} is not a valid manifest: ${problems}. Fix the field the path points to.`,
    { cause },
  )
}

/** Two canChange names where one is inside the other, which a change could not set both of. */
export function overlappingCanChange(
  declared: Declared,
  parent: string,
  child: string,
): BuildError {
  return new BuildError(
    'invalid-manifest',
    `${declared.cls} has canChange names ${parent} and ${child}, and ${child} is inside ${parent}. ` +
      `Keep one of them: a change cannot set a field and a field inside it.`,
  )
}

/** A changeKinds problem: the key or kind it names and the fix, under the approval's class. */
export function badChangeKinds(declared: Declared, problem: string, fix: string): BuildError {
  return new BuildError(
    'invalid-manifest',
    `${declared.cls} has changeKinds that ${problem}. ${fix}`,
  )
}
